package codemode

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dop251/goja"
	"github.com/ironystock/agentic-obs/v2/internal/automation"
	"github.com/ironystock/agentic-obs/v2/internal/obs"
	"github.com/ironystock/agentic-obs/v2/internal/storage"
)

// DestructiveGuard validates or elicits confirmation before executing destructive OBS requests.
type DestructiveGuard func(ctx context.Context, instance, requestType string, params map[string]any) error

// SandboxOptions configures execution limits and service bindings for the JS sandbox.
type SandboxOptions struct {
	OBSMgr     *obs.Manager
	DB         *storage.DB
	Automation *automation.Engine
	Timeout    time.Duration
	MaxCalls   int
}

// ExecuteRequest defines a Code Mode script execution request.
type ExecuteRequest struct {
	Code     string
	Instance string
	DryRun   bool
	Guard    DestructiveGuard
}

// CallTrace records one OBS/helper call performed during script execution.
type CallTrace struct {
	Instance    string         `json:"instance"`
	RequestType string         `json:"request_type"`
	Params      map[string]any `json:"params,omitempty"`
	DryRun      bool           `json:"dry_run,omitempty"`
	Success     bool           `json:"success"`
	Error       string         `json:"error,omitempty"`
}

// ExecuteResult captures the structured return value, console logs, call trace, and timing.
type ExecuteResult struct {
	Result     any         `json:"result,omitempty"`
	Logs       []string    `json:"logs,omitempty"`
	Calls      []CallTrace `json:"calls,omitempty"`
	DryRun     bool        `json:"dry_run"`
	DurationMs int64       `json:"duration_ms"`
}

// Sandbox runs agent-authored JavaScript in an isolated pure-Go goja VM with
// hard timeout, call-budget limits, and unified destructive-action policy enforcement.
type Sandbox struct {
	opts SandboxOptions
}

// NewSandbox creates a new isolated pure-Go Code Mode sandbox.
func NewSandbox(opts SandboxOptions) *Sandbox {
	if opts.Timeout <= 0 {
		opts.Timeout = 5 * time.Second
	}
	if opts.MaxCalls <= 0 {
		opts.MaxCalls = 64
	}
	return &Sandbox{opts: opts}
}

// Execute evaluates req.Code inside a fresh goja VM with an IIFE wrapper so `return ...` works naturally.
func (s *Sandbox) Execute(ctx context.Context, req ExecuteRequest) (*ExecuteResult, error) {
	if strings.TrimSpace(req.Code) == "" {
		return nil, errors.New("code cannot be empty")
	}

	start := time.Now()
	runCtx, cancel := context.WithTimeout(ctx, s.opts.Timeout)
	defer cancel()

	vm := goja.New()
	vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))

	// Interrupt VM automatically if runCtx expires or is cancelled.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-runCtx.Done():
			vm.Interrupt(runCtx.Err())
		case <-done:
		}
	}()

	var (
		mu       sync.Mutex
		logs     []string
		traces   []CallTrace
		callUsed atomic.Int32
	)

	consumeBudget := func() error {
		if int(callUsed.Add(1)) > s.opts.MaxCalls {
			return fmt.Errorf("sandbox call budget exceeded (max %d calls per execution)", s.opts.MaxCalls)
		}
		return nil
	}

	recordTrace := func(tr CallTrace) {
		mu.Lock()
		traces = append(traces, tr)
		mu.Unlock()
	}

	resolveInstance := func(override string) string {
		if override != "" {
			return override
		}
		if req.Instance != "" {
			return req.Instance
		}
		if s.opts.OBSMgr != nil {
			return s.opts.OBSMgr.DefaultInstance()
		}
		return "default"
	}

	callOBS := func(requestType string, params map[string]any, instanceOverride string) (map[string]any, error) {
		if err := runCtx.Err(); err != nil {
			return nil, err
		}
		if err := consumeBudget(); err != nil {
			return nil, err
		}
		inst := resolveInstance(instanceOverride)
		if _, ok := obs.LookupRequest(requestType); !ok {
			err := fmt.Errorf("unknown OBS request %q", requestType)
			recordTrace(CallTrace{Instance: inst, RequestType: requestType, Params: params, DryRun: req.DryRun, Success: false, Error: err.Error()})
			return nil, err
		}
		if req.DryRun {
			recordTrace(CallTrace{Instance: inst, RequestType: requestType, Params: params, DryRun: true, Success: true})
			return map[string]any{"dry_run": true, "would_call": requestType, "instance": inst, "params": params}, nil
		}
		if obs.IsDestructiveRequest(requestType) && req.Guard != nil {
			if err := req.Guard(runCtx, inst, requestType, params); err != nil {
				recordTrace(CallTrace{Instance: inst, RequestType: requestType, Params: params, Success: false, Error: err.Error()})
				return nil, err
			}
		}
		if s.opts.OBSMgr == nil {
			return nil, errors.New("OBS manager unavailable")
		}
		ctrl, canon, err := s.opts.OBSMgr.Get(inst)
		if err != nil {
			recordTrace(CallTrace{Instance: inst, RequestType: requestType, Params: params, Success: false, Error: err.Error()})
			return nil, err
		}
		resp, err := ctrl.CallRaw(runCtx, requestType, params)
		tr := CallTrace{Instance: canon, RequestType: requestType, Params: params, Success: err == nil}
		if err != nil {
			tr.Error = err.Error()
		}
		recordTrace(tr)
		return resp, err
	}

	// Install console.log
	consoleObj := vm.NewObject()
	_ = consoleObj.Set("log", func(call goja.FunctionCall) goja.Value {
		parts := make([]string, len(call.Arguments))
		for i, arg := range call.Arguments {
			parts[i] = arg.String()
		}
		mu.Lock()
		logs = append(logs, strings.Join(parts, " "))
		mu.Unlock()
		return goja.Undefined()
	})
	_ = vm.Set("console", consoleObj)

	// Install obs bridge API
	obsObj := vm.NewObject()
	_ = obsObj.Set("call", func(requestType string, params map[string]any, instance ...string) map[string]any {
		inst := ""
		if len(instance) > 0 {
			inst = instance[0]
		}
		resp, err := callOBS(requestType, params, inst)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return resp
	})

	_ = obsObj.Set("batch", func(reqs []map[string]any, haltOnFailure bool, instance ...string) []obs.BatchResult {
		inst := ""
		if len(instance) > 0 {
			inst = instance[0]
		}
		results := make([]obs.BatchResult, 0, len(reqs))
		for i, raw := range reqs {
			rt, _ := raw["requestType"].(string)
			rd, _ := raw["requestData"].(map[string]any)
			resp, err := callOBS(rt, rd, inst)
			step := obs.BatchResult{
				Index:       i,
				RequestType: rt,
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
		return results
	})

	_ = obsObj.Set("instances", func() []obs.ConnectionStatus {
		if s.opts.OBSMgr == nil {
			return nil
		}
		return s.opts.OBSMgr.StatusAll(runCtx)
	})

	_ = obsObj.Set("sleep", func(ms int) {
		if ms <= 0 {
			return
		}
		timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
		defer timer.Stop()
		select {
		case <-runCtx.Done():
			panic(vm.NewGoError(runCtx.Err()))
		case <-timer.C:
		}
	})

	// Presets helper namespace
	presetsObj := vm.NewObject()
	_ = presetsObj.Set("list", func(sceneName string, instance ...string) []*storage.ScenePreset {
		if s.opts.DB == nil {
			return nil
		}
		inst := ""
		if len(instance) > 0 {
			inst = instance[0]
		}
		list, err := s.opts.DB.ListScenePresets(runCtx, inst, sceneName)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return list
	})
	_ = presetsObj.Set("apply", func(name string, instance ...string) map[string]any {
		if err := consumeBudget(); err != nil {
			panic(vm.NewGoError(err))
		}
		inst := resolveInstance("")
		if len(instance) > 0 && instance[0] != "" {
			inst = instance[0]
		}
		if req.DryRun {
			recordTrace(CallTrace{Instance: inst, RequestType: "presets.apply", Params: map[string]any{"name": name}, DryRun: true, Success: true})
			return map[string]any{"dry_run": true, "preset": name, "instance": inst}
		}
		preset, err := s.opts.DB.GetScenePreset(runCtx, inst, name)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		ctrl, _, err := s.opts.OBSMgr.Get(inst)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		states := make([]obs.SourceState, len(preset.Sources))
		for i, src := range preset.Sources {
			states[i] = obs.SourceState{Name: src.Name, Visible: src.Visible, Settings: src.Settings}
		}
		if err := ctrl.ApplyScenePreset(runCtx, preset.SceneName, states); err != nil {
			panic(vm.NewGoError(err))
		}
		recordTrace(CallTrace{Instance: inst, RequestType: "presets.apply", Params: map[string]any{"name": name}, Success: true})
		return map[string]any{"applied": true, "preset": name, "scene": preset.SceneName}
	})
	_ = obsObj.Set("presets", presetsObj)

	// Automation helper namespace
	autoObj := vm.NewObject()
	_ = autoObj.Set("list", func(enabledOnly bool) []*storage.AutomationRule {
		if s.opts.DB == nil {
			return nil
		}
		list, err := s.opts.DB.ListAutomationRules(runCtx, enabledOnly)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return list
	})
	_ = autoObj.Set("trigger", func(ruleName string) any {
		if err := consumeBudget(); err != nil {
			panic(vm.NewGoError(err))
		}
		if req.DryRun {
			recordTrace(CallTrace{Instance: resolveInstance(""), RequestType: "automation.trigger", Params: map[string]any{"rule": ruleName}, DryRun: true, Success: true})
			return map[string]any{"dry_run": true, "rule": ruleName}
		}
		if s.opts.Automation == nil {
			panic(vm.NewGoError(errors.New("automation engine unavailable")))
		}
		res, err := s.opts.Automation.ExecuteRuleByName(runCtx, ruleName, nil)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		recordTrace(CallTrace{Instance: res.Instance, RequestType: "automation.trigger", Params: map[string]any{"rule": ruleName}, Success: true})
		return res
	})
	_ = obsObj.Set("automation", autoObj)

	// Screenshots helper namespace
	shotsObj := vm.NewObject()
	_ = shotsObj.Set("list", func(instance ...string) []*storage.ScreenshotSource {
		if s.opts.DB == nil {
			return nil
		}
		inst := ""
		if len(instance) > 0 {
			inst = instance[0]
		}
		list, err := s.opts.DB.ListScreenshotSources(runCtx, inst)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return list
	})
	_ = obsObj.Set("screenshots", shotsObj)

	_ = vm.Set("obs", obsObj)

	wrapped := fmt.Sprintf("(function() {\n%s\n})()", req.Code)
	val, err := vm.RunString(wrapped)
	durationMs := time.Since(start).Milliseconds()

	if err != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return &ExecuteResult{Logs: logs, Calls: traces, DryRun: req.DryRun, DurationMs: durationMs},
				fmt.Errorf("script timed out after %s", s.opts.Timeout)
		}
		return &ExecuteResult{Logs: logs, Calls: traces, DryRun: req.DryRun, DurationMs: durationMs},
			fmt.Errorf("script error: %w", err)
	}

	var exported any
	if val != nil && !goja.IsUndefined(val) && !goja.IsNull(val) {
		exported = val.Export()
	}

	return &ExecuteResult{
		Result:     exported,
		Logs:       logs,
		Calls:      traces,
		DryRun:     req.DryRun,
		DurationMs: durationMs,
	}, nil
}
