// Package codemode implements the MCP "Code Mode" search-and-execute pattern for OBS Studio
// using an auto-indexed obs-websocket v5.7+ catalog and an isolated pure-Go goja JS sandbox.
package codemode

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ironystock/agentic-obs/v2/internal/obs"
)

// CatalogEntry describes one searchable OBS request or agentic-obs helper function.
type CatalogEntry struct {
	Name        string          `json:"name"`
	Category    string          `json:"category"`
	Kind        string          `json:"kind"` // "obs_request" or "helper"
	Signature   string          `json:"signature"`
	Destructive bool            `json:"destructive,omitempty"`
	Params      []obs.ParamMeta `json:"params,omitempty"`
	Response    []obs.ParamMeta `json:"response,omitempty"`
	Notes       string          `json:"notes,omitempty"`
}

var helperEntries = []CatalogEntry{
	{
		Name:      "obs.call",
		Category:  "CodeMode",
		Kind:      "helper",
		Signature: `obs.call(requestType: string, params?: object, instance?: string): object`,
		Notes:     "Invoke any obs-websocket v5.7+ request by name. Destructive requests pass through policy confirmation.",
	},
	{
		Name:      "obs.batch",
		Category:  "CodeMode",
		Kind:      "helper",
		Signature: `obs.batch(requests: { requestType: string, requestData?: object }[], haltOnFailure?: boolean, instance?: string): BatchResult[]`,
		Notes:     "Execute multiple OBS requests sequentially in one round trip.",
	},
	{
		Name:      "obs.instances",
		Category:  "CodeMode",
		Kind:      "helper",
		Signature: `obs.instances(): ConnectionStatus[]`,
		Notes:     "List all configured OBS Studio instances and their connection states.",
	},
	{
		Name:      "obs.presets.list",
		Category:  "Presets",
		Kind:      "helper",
		Signature: `obs.presets.list(sceneName?: string, instance?: string): ScenePreset[]`,
		Notes:     "List saved SQLite scene presets.",
	},
	{
		Name:      "obs.presets.apply",
		Category:  "Presets",
		Kind:      "helper",
		Signature: `obs.presets.apply(presetName: string, instance?: string): { applied: true, scene: string }`,
		Notes:     "Apply a saved scene preset to OBS.",
	},
	{
		Name:      "obs.automation.list",
		Category:  "Automation",
		Kind:      "helper",
		Signature: `obs.automation.list(enabledOnly?: boolean): AutomationRule[]`,
		Notes:     "List configured automation rules.",
	},
	{
		Name:      "obs.automation.trigger",
		Category:  "Automation",
		Kind:      "helper",
		Signature: `obs.automation.trigger(ruleName: string): ExecutionResult`,
		Notes:     "Trigger a named automation rule immediately.",
	},
	{
		Name:      "obs.screenshots.list",
		Category:  "Visual",
		Kind:      "helper",
		Signature: `obs.screenshots.list(instance?: string): ScreenshotSource[]`,
		Notes:     "List configured periodic screenshot monitoring sources.",
	},
	{
		Name:      "obs.sleep",
		Category:  "CodeMode",
		Kind:      "helper",
		Signature: `obs.sleep(ms: number): void`,
		Notes:     "Pause script execution (context-cancellable, bounded by sandbox timeout).",
	},
}

// Search queries the combined obs-websocket v5.7+ and agentic-obs helper catalog.
func Search(query, category string, limit int) []CatalogEntry {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	all := buildFullCatalog()
	qLower := strings.ToLower(strings.TrimSpace(query))
	catLower := strings.ToLower(strings.TrimSpace(category))
	tokens := strings.Fields(qLower)

	type scored struct {
		entry CatalogEntry
		score int
	}

	var matches []scored
	for _, entry := range all {
		if catLower != "" && strings.ToLower(entry.Category) != catLower {
			continue
		}
		if len(tokens) == 0 {
			matches = append(matches, scored{entry: entry, score: 1})
			continue
		}
		s := scoreEntry(entry, qLower, tokens)
		if s > 0 {
			matches = append(matches, scored{entry: entry, score: s})
		}
	}

	slices.SortFunc(matches, func(a, b scored) int {
		if a.score != b.score {
			return b.score - a.score
		}
		return strings.Compare(a.entry.Name, b.entry.Name)
	})

	if len(matches) > limit {
		matches = matches[:limit]
	}
	out := make([]CatalogEntry, len(matches))
	for i, m := range matches {
		out[i] = m.entry
	}
	return out
}

// Categories returns the sorted list of searchable catalog categories.
func Categories() []string {
	seen := map[string]bool{}
	for _, e := range buildFullCatalog() {
		seen[e.Category] = true
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func buildFullCatalog() []CatalogEntry {
	obsCat := obs.Catalog()
	out := make([]CatalogEntry, 0, len(obsCat)+len(helperEntries))
	out = append(out, helperEntries...)
	for _, req := range obsCat {
		out = append(out, CatalogEntry{
			Name:        req.Name,
			Category:    req.Category,
			Kind:        "obs_request",
			Signature:   formatRequestSignature(req),
			Destructive: req.Destructive,
			Params:      req.Params,
			Response:    req.Response,
		})
	}
	return out
}

func formatRequestSignature(req obs.RequestMeta) string {
	var params []string
	for _, p := range req.Params {
		opt := ""
		if p.Optional {
			opt = "?"
		}
		params = append(params, fmt.Sprintf("%s%s: %s", p.Name, opt, p.Type))
	}
	var resp []string
	for _, r := range req.Response {
		resp = append(resp, fmt.Sprintf("%s: %s", r.Name, r.Type))
	}
	paramObj := "{}"
	if len(params) > 0 {
		paramObj = "{ " + strings.Join(params, ", ") + " }"
	}
	respObj := "{}"
	if len(resp) > 0 {
		respObj = "{ " + strings.Join(resp, ", ") + " }"
	}
	return fmt.Sprintf(`obs.call(%q, %s) => %s`, req.Name, paramObj, respObj)
}

func scoreEntry(entry CatalogEntry, fullQuery string, tokens []string) int {
	nameLower := strings.ToLower(entry.Name)
	catLower := strings.ToLower(entry.Category)
	sigLower := strings.ToLower(entry.Signature)
	notesLower := strings.ToLower(entry.Notes)

	if nameLower == fullQuery {
		return 100
	}
	score := 0
	if strings.Contains(nameLower, fullQuery) {
		score += 40
	}
	matchedTokens := 0
	for _, tok := range tokens {
		hit := false
		if strings.Contains(nameLower, tok) {
			score += 20
			hit = true
		}
		if strings.Contains(catLower, tok) {
			score += 12
			hit = true
		}
		if strings.Contains(sigLower, tok) {
			score += 8
			hit = true
		}
		if strings.Contains(notesLower, tok) {
			score += 5
			hit = true
		}
		if hit {
			matchedTokens++
		}
	}
	if matchedTokens == 0 {
		return 0
	}
	if matchedTokens == len(tokens) {
		score += 15
	}
	return score
}
