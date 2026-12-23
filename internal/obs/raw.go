package obs

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/andreykaipov/goobs"
)

// ParamMeta describes one JSON field on an obs-websocket request or response.
type ParamMeta struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Optional bool   `json:"optional,omitempty"`
}

// RequestMeta describes one auto-discovered obs-websocket v5.7+ request.
type RequestMeta struct {
	Name        string      `json:"name"`
	Category    string      `json:"category"`
	Destructive bool        `json:"destructive,omitempty"`
	Params      []ParamMeta `json:"params,omitempty"`
	Response    []ParamMeta `json:"response,omitempty"`
}

type methodBinding struct {
	meta          RequestMeta
	categoryIndex int
	methodIndex   int
	paramsType    reflect.Type // nil if method takes no params
}

var (
	catalogOnce     sync.Once
	catalogEntries  []RequestMeta
	catalogBindings map[string]methodBinding
)

// destructiveRequests lists obs-websocket requests that affect live broadcast state
// or permanently remove user resources. Enforced identically by Direct Tools and Code Mode.
var destructiveRequests = map[string]bool{
	"StartStream":               true,
	"StopStream":                true,
	"ToggleStream":              true,
	"RemoveScene":               true,
	"RemoveInput":               true,
	"RemoveSceneItem":           true,
	"RemoveSourceFilter":        true,
	"RemoveProfile":             true,
	"SetCurrentProfile":         true,
	"SetCurrentSceneCollection": true,
	"SetStreamServiceSettings":  true,
}

// IsDestructiveRequest reports whether requestType requires explicit confirmation / policy checks.
func IsDestructiveRequest(requestType string) bool {
	return destructiveRequests[requestType]
}

func initCatalog() {
	catalogOnce.Do(func() {
		catalogBindings = make(map[string]methodBinding)
		catType := reflect.TypeOf(goobs.Categories{})

		for i := range catType.NumField() {
			field := catType.Field(i)
			if !field.IsExported() || field.Type.Kind() != reflect.Pointer {
				continue
			}
			category := field.Name
			clientType := field.Type

			for m := range clientType.NumMethod() {
				method := clientType.Method(m)
				if !method.IsExported() || method.Name == "NewClient" {
					continue
				}
				mt := method.Type
				// Generated goobs methods have signature:
				//   func(*Client, ...*FooParams) (*FooResponse, error)
				// or
				//   func(*Client, *FooParams) (*FooResponse, error)
				// or
				//   func(*Client) (*FooResponse, error)
				if mt.NumOut() != 2 || !mt.Out(1).Implements(reflect.TypeOf((*error)(nil)).Elem()) {
					continue
				}

				var paramsType reflect.Type
				var params []ParamMeta
				if mt.NumIn() == 2 {
					argType := mt.In(1)
					if mt.IsVariadic() && argType.Kind() == reflect.Slice {
						argType = argType.Elem()
					}
					if argType.Kind() == reflect.Pointer && argType.Elem().Kind() == reflect.Struct {
						paramsType = argType.Elem()
						params = extractStructFields(paramsType)
					}
				}

				var respFields []ParamMeta
				if mt.Out(0).Kind() == reflect.Pointer && mt.Out(0).Elem().Kind() == reflect.Struct {
					respFields = extractStructFields(mt.Out(0).Elem())
				}

				meta := RequestMeta{
					Name:        method.Name,
					Category:    category,
					Destructive: IsDestructiveRequest(method.Name),
					Params:      params,
					Response:    respFields,
				}
				catalogEntries = append(catalogEntries, meta)
				catalogBindings[method.Name] = methodBinding{
					meta:          meta,
					categoryIndex: i,
					methodIndex:   m,
					paramsType:    paramsType,
				}
			}
		}

		slices.SortFunc(catalogEntries, func(a, b RequestMeta) int {
			if c := strings.Compare(a.Category, b.Category); c != 0 {
				return c
			}
			return strings.Compare(a.Name, b.Name)
		})
	})
}

func extractStructFields(t reflect.Type) []ParamMeta {
	var fields []ParamMeta
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		if name == "" {
			name = f.Name
		}
		optional := strings.Contains(opts, "omitempty") || f.Type.Kind() == reflect.Pointer
		fields = append(fields, ParamMeta{
			Name:     name,
			Type:     friendlyTypeName(f.Type),
			Optional: optional,
		})
	}
	return fields
}

func friendlyTypeName(t reflect.Type) string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return "number"
	case reflect.Slice, reflect.Array:
		return friendlyTypeName(t.Elem()) + "[]"
	case reflect.Map:
		return "object"
	case reflect.Struct:
		return "object(" + t.Name() + ")"
	default:
		return "any"
	}
}

// Catalog returns every obs-websocket v5.7+ request auto-discovered from goobs.
func Catalog() []RequestMeta {
	initCatalog()
	return slices.Clone(catalogEntries)
}

// LookupRequest returns metadata for a single obs-websocket request by name.
func LookupRequest(name string) (RequestMeta, bool) {
	initCatalog()
	b, ok := catalogBindings[name]
	if !ok {
		return RequestMeta{}, false
	}
	return b.meta, true
}

// CallRaw invokes any obs-websocket v5.7+ request by name with a JSON-compatible parameter map.
func (c *Client) CallRaw(ctx context.Context, requestType string, params map[string]any) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	initCatalog()

	binding, ok := catalogBindings[requestType]
	if !ok {
		return nil, fmt.Errorf("unknown OBS request %q (use obs_search to discover valid request types)", requestType)
	}

	conn, err := c.connectedClient()
	if err != nil {
		return nil, err
	}

	catVal := reflect.ValueOf(&conn.Categories).Elem().Field(binding.categoryIndex)
	if !catVal.IsValid() || catVal.IsNil() {
		return nil, fmt.Errorf("OBS category %q unavailable", binding.meta.Category)
	}

	methodVal := catVal.Method(binding.methodIndex)
	var callArgs []reflect.Value
	if binding.paramsType != nil {
		paramPtr := reflect.New(binding.paramsType)
		if len(params) > 0 {
			rawJSON, err := json.Marshal(params)
			if err != nil {
				return nil, fmt.Errorf("marshal params for %s: %w", requestType, err)
			}
			if err := json.Unmarshal(rawJSON, paramPtr.Interface()); err != nil {
				return nil, fmt.Errorf("decode params for %s: %w", requestType, err)
			}
		}
		callArgs = []reflect.Value{paramPtr}
	}

	results := methodVal.Call(callArgs)
	if errVal := results[1]; !errVal.IsNil() {
		return nil, fmt.Errorf("OBS %s failed: %w", requestType, errVal.Interface().(error))
	}

	out := map[string]any{}
	if respVal := results[0]; respVal.IsValid() && !respVal.IsNil() {
		b, err := json.Marshal(respVal.Interface())
		if err != nil {
			return nil, fmt.Errorf("marshal response for %s: %w", requestType, err)
		}
		if len(b) > 0 && string(b) != "null" {
			_ = json.Unmarshal(b, &out)
		}
	}
	return out, nil
}

// CallBatch executes a sequence of obs-websocket requests and returns per-step results.
func (c *Client) CallBatch(ctx context.Context, reqs []BatchRequest, haltOnFailure bool) ([]BatchResult, error) {
	results := make([]BatchResult, 0, len(reqs))
	for i, req := range reqs {
		if err := ctx.Err(); err != nil {
			return results, err
		}
		resp, err := c.CallRaw(ctx, req.RequestType, req.RequestData)
		step := BatchResult{
			Index:       i,
			RequestType: req.RequestType,
			Success:     err == nil,
			Response:    resp,
		}
		if err != nil {
			step.Error = err.Error()
		}
		results = append(results, step)
		if err != nil && haltOnFailure {
			break
		}
	}
	return results, nil
}
