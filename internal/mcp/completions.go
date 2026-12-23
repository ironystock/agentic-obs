package mcp

import (
	"context"
	"strings"
	"sync"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// completionCache is per-Server (zero global mutable state).
type completionCache struct {
	mu      sync.RWMutex
	ttl     time.Duration
	scenes  map[string]cachedStrings
	presets map[string]cachedStrings
}

type cachedStrings struct {
	values    []string
	expiresAt time.Time
}

func newCompletionCache(ttl time.Duration) *completionCache {
	return &completionCache{
		ttl:     ttl,
		scenes:  make(map[string]cachedStrings),
		presets: make(map[string]cachedStrings),
	}
}

func (c *completionCache) invalidateScenes() {
	c.mu.Lock()
	c.scenes = make(map[string]cachedStrings)
	c.mu.Unlock()
}

func (s *Server) handleCompletion(ctx context.Context, req *mcpsdk.CompleteRequest) (*mcpsdk.CompleteResult, error) {
	if req == nil || req.Params == nil || req.Params.Ref == nil {
		return emptyCompletion(), nil
	}

	argName := req.Params.Argument.Name
	prefix := req.Params.Argument.Value

	// Honor MCP CompleteContext (e.g. previously entered "instance" argument).
	instance := s.obsMgr.DefaultInstance()
	if req.Params.Context != nil {
		if ctxInst, ok := req.Params.Context.Arguments["instance"]; ok && ctxInst != "" {
			instance = ctxInst
		}
	}

	var candidates []string
	switch argName {
	case "instance":
		candidates = s.obsMgr.Names()
	case "scene_name", "sceneName":
		candidates = s.cachedSceneNames(ctx, instance)
	case "preset_name", "presetName":
		candidates = s.cachedPresetNames(ctx, instance)
	case "sourceName":
		if sources, err := s.db.ListScreenshotSources(ctx, instance); err == nil {
			for _, src := range sources {
				candidates = append(candidates, src.Name)
			}
		}
	case "skill":
		for _, sk := range s.skills.List() {
			candidates = append(candidates, sk.Name)
		}
	case "trigger_type":
		candidates = []string{"event", "schedule", "manual"}
	}

	filtered := filterPrefix(candidates, prefix)
	return &mcpsdk.CompleteResult{
		Completion: mcpsdk.CompletionResultDetails{
			Values:  filtered,
			Total:   len(filtered),
			HasMore: false,
		},
	}, nil
}

func (s *Server) cachedSceneNames(ctx context.Context, instance string) []string {
	s.compCache.mu.RLock()
	if entry, ok := s.compCache.scenes[instance]; ok && time.Now().Before(entry.expiresAt) {
		s.compCache.mu.RUnlock()
		return entry.values
	}
	s.compCache.mu.RUnlock()

	ctrl, _, err := s.obsMgr.Get(instance)
	if err != nil || !ctrl.IsConnected() {
		return nil
	}
	scenes, _, _, err := ctrl.GetSceneList(ctx, "")
	if err != nil {
		return nil
	}
	s.compCache.mu.Lock()
	s.compCache.scenes[instance] = cachedStrings{values: scenes, expiresAt: time.Now().Add(s.compCache.ttl)}
	s.compCache.mu.Unlock()
	return scenes
}

func (s *Server) cachedPresetNames(ctx context.Context, instance string) []string {
	s.compCache.mu.RLock()
	if entry, ok := s.compCache.presets[instance]; ok && time.Now().Before(entry.expiresAt) {
		s.compCache.mu.RUnlock()
		return entry.values
	}
	s.compCache.mu.RUnlock()

	if s.db == nil {
		return nil
	}
	list, err := s.db.ListScenePresets(ctx, instance, "")
	if err != nil {
		return nil
	}
	names := make([]string, len(list))
	for i, p := range list {
		names[i] = p.Name
	}
	s.compCache.mu.Lock()
	s.compCache.presets[instance] = cachedStrings{values: names, expiresAt: time.Now().Add(s.compCache.ttl)}
	s.compCache.mu.Unlock()
	return names
}

func filterPrefix(vals []string, prefix string) []string {
	if prefix == "" {
		return vals
	}
	low := strings.ToLower(prefix)
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		if strings.HasPrefix(strings.ToLower(v), low) {
			out = append(out, v)
		}
	}
	return out
}

func emptyCompletion() *mcpsdk.CompleteResult {
	return &mcpsdk.CompleteResult{
		Completion: mcpsdk.CompletionResultDetails{Values: []string{}},
	}
}
