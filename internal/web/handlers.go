package web

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/ironystock/agentic-obs/v2/internal/buildinfo"
	"github.com/ironystock/agentic-obs/v2/internal/config"
	"github.com/ironystock/agentic-obs/v2/internal/docs"
	"github.com/ironystock/agentic-obs/v2/internal/obs"
	"github.com/ironystock/agentic-obs/v2/internal/storage"
)

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"app":     buildinfo.AppName,
		"version": buildinfo.Version,
		"uptime":  time.Since(s.startTime).Round(time.Second).String(),
	})
}

func (s *Server) handleServerCard(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cache-Control", "public, max-age=30")
	if s.mcpServer == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"name":    buildinfo.AppName,
			"version": buildinfo.Version,
		})
		return
	}
	writeJSON(w, http.StatusOK, s.mcpServer.ServerCard())
}

func (s *Server) handleAPIStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var instances []obs.OBSStatus
	defaultInst := s.cfg.OBS.DefaultInstance
	if s.obsMgr != nil {
		defaultInst = s.obsMgr.DefaultInstance()
		for _, name := range s.obsMgr.Names() {
			ctrl, _, err := s.obsMgr.Get(name)
			if err != nil {
				continue
			}
			st, err := ctrl.GetOBSStatus(ctx)
			if err != nil || st == nil {
				instances = append(instances, obs.OBSStatus{
					Instance:  name,
					State:     ctrl.State(),
					Connected: ctrl.IsConnected(),
				})
				continue
			}
			instances = append(instances, *st)
		}
	}
	if instances == nil {
		instances = []obs.OBSStatus{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"version":          buildinfo.Version,
		"uptime":           time.Since(s.startTime).Round(time.Second).String(),
		"default_instance": defaultInst,
		"instances":        instances,
		"mcp_endpoint":     "/mcp",
		"server_card_url":  "/.well-known/mcp/server-card.json",
	})
}

func (s *Server) handleAPIScenes(w http.ResponseWriter, r *http.Request) {
	if s.obsMgr == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "OBS manager unavailable")
		return
	}
	instParam := r.URL.Query().Get("instance")
	canvasUUID := r.URL.Query().Get("canvas_uuid")
	ctrl, inst, err := s.obsMgr.Get(instParam)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}
	if !ctrl.IsConnected() {
		writeJSON(w, http.StatusOK, map[string]any{
			"instance":        inst,
			"scenes":          []any{},
			"studio_mode":     false,
			"current_program": "",
			"current_preview": "",
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	names, prog, prev, err := ctrl.GetSceneList(ctx, canvasUUID)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	studioMode, _ := ctrl.GetStudioMode(ctx)

	type sceneItem struct {
		Name         string `json:"name"`
		IsProgram    bool   `json:"is_program"`
		IsPreview    bool   `json:"is_preview"`
		ThumbnailURL string `json:"thumbnail_url"`
	}
	items := make([]sceneItem, 0, len(names))
	for _, n := range names {
		items = append(items, sceneItem{
			Name:         n,
			IsProgram:    n == prog,
			IsPreview:    n == prev,
			ThumbnailURL: fmt.Sprintf("/api/v1/scenes/%s/thumbnail?instance=%s", url.PathEscape(n), url.QueryEscape(inst)),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"instance":        inst,
		"scenes":          items,
		"studio_mode":     studioMode,
		"current_program": prog,
		"current_preview": prev,
	})
}

func (s *Server) handleAPISceneThumbnail(w http.ResponseWriter, r *http.Request) {
	if s.obsMgr == nil {
		http.Error(w, "OBS manager unavailable", http.StatusServiceUnavailable)
		return
	}
	sceneName := r.PathValue("name")
	if sceneName == "" || strings.Contains(sceneName, "..") || strings.ContainsAny(sceneName, `/\`) {
		http.Error(w, "invalid scene name", http.StatusBadRequest)
		return
	}
	ctrl, inst, err := s.obsMgr.Get(r.URL.Query().Get("instance"))
	if err != nil || !ctrl.IsConnected() {
		http.Error(w, "OBS instance unavailable", http.StatusServiceUnavailable)
		return
	}

	cacheKey := inst + "\x00" + sceneName
	ttl := time.Duration(s.cfg.Web.ThumbnailCacheSec) * time.Second
	if ttl > 0 {
		s.thumbMu.RLock()
		cached, ok := s.thumbCache[cacheKey]
		s.thumbMu.RUnlock()
		if ok && time.Now().Before(cached.expiresAt) {
			w.Header().Set("Content-Type", sanitizeImageMIME(cached.mimeType))
			w.Header().Set("Cache-Control", fmt.Sprintf("private, max-age=%d", s.cfg.Web.ThumbnailCacheSec))
			_, _ = w.Write(cached.data) //nolint:gosec // G705: cached binary image bytes served with strict image/* Content-Type and nosniff
			return
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	data, mime, err := ctrl.TakeScreenshot(ctx, obs.ScreenshotOptions{
		SourceName: sceneName,
		Format:     "jpg",
		Width:      480,
		Height:     270,
		Quality:    70,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	if ttl > 0 {
		s.thumbMu.Lock()
		s.thumbCache[cacheKey] = cachedThumb{
			data:      data,
			mimeType:  mime,
			expiresAt: time.Now().Add(ttl),
		}
		s.thumbMu.Unlock()
	}

	mime = sanitizeImageMIME(mime)
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", fmt.Sprintf("private, max-age=%d", max(s.cfg.Web.ThumbnailCacheSec, 0)))
	_, _ = w.Write(data) //nolint:gosec // G705: binary image bytes served with strict image/* Content-Type and nosniff
}

func (s *Server) handleAPIAudio(w http.ResponseWriter, r *http.Request) {
	if s.obsMgr == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "OBS manager unavailable")
		return
	}
	ctrl, inst, err := s.obsMgr.Get(r.URL.Query().Get("instance"))
	if err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}
	if !ctrl.IsConnected() {
		writeJSON(w, http.StatusOK, map[string]any{"instance": inst, "inputs": []any{}})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	inputs, err := ctrl.ListAudioInputs(ctx)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	if inputs == nil {
		inputs = []obs.AudioInput{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"instance": inst, "inputs": inputs})
}

func (s *Server) handleAPIAutomation(w http.ResponseWriter, r *http.Request) {
	if s.db == nil {
		writeJSON(w, http.StatusOK, map[string]any{"rules": []any{}, "executions": []any{}})
		return
	}
	rules, err := s.db.ListAutomationRules(r.Context(), false)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	execs, err := s.db.ListRuleExecutions(r.Context(), 0, 30)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if rules == nil {
		rules = []*storage.AutomationRule{}
	}
	if execs == nil {
		execs = []storage.RuleExecution{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules, "executions": execs})
}

func (s *Server) handleAPIScreenshots(w http.ResponseWriter, r *http.Request) {
	if s.db == nil {
		writeJSON(w, http.StatusOK, map[string]any{"sources": []any{}})
		return
	}
	inst := r.URL.Query().Get("instance")
	sources, err := s.db.ListScreenshotSources(r.Context(), inst)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	type sourceView struct {
		ID          int64  `json:"id"`
		Instance    string `json:"instance"`
		Name        string `json:"name"`
		SourceName  string `json:"source_name"`
		CadenceMs   int    `json:"cadence_ms"`
		ImageFormat string `json:"image_format"`
		Enabled     bool   `json:"enabled"`
		URL         string `json:"url"`
	}
	out := make([]sourceView, 0, len(sources))
	for _, src := range sources {
		out = append(out, sourceView{
			ID:          src.ID,
			Instance:    src.Instance,
			Name:        src.Name,
			SourceName:  src.SourceName,
			CadenceMs:   src.CadenceMs,
			ImageFormat: src.ImageFormat,
			Enabled:     src.Enabled,
			URL:         fmt.Sprintf("/screenshot/%s?instance=%s", url.PathEscape(src.Name), url.QueryEscape(src.Instance)),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"sources": out})
}

func (s *Server) handleScreenshotImage(w http.ResponseWriter, r *http.Request) {
	if s.db == nil {
		http.Error(w, "storage unavailable", http.StatusServiceUnavailable)
		return
	}
	name := r.PathValue("name")
	if name == "" || strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		http.Error(w, "invalid screenshot source name", http.StatusBadRequest)
		return
	}
	inst := r.URL.Query().Get("instance")
	if inst == "" {
		inst = s.cfg.OBS.DefaultInstance
	}
	src, err := s.db.GetScreenshotSourceByName(r.Context(), inst, name)
	if err != nil {
		http.Error(w, "screenshot source not found", http.StatusNotFound)
		return
	}
	shot, err := s.db.GetLatestScreenshot(r.Context(), src.ID)
	if err != nil {
		http.Error(w, "no captured screenshot available yet", http.StatusNotFound)
		return
	}
	mime := sanitizeImageMIME(shot.MimeType)
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(shot.ImageData)))
	_, _ = w.Write(shot.ImageData) //nolint:gosec // G705: binary image bytes served with strict image/* Content-Type and nosniff
}

func sanitizeImageMIME(mime string) string {
	switch mime {
	case "image/png", "image/jpeg", "image/webp":
		return mime
	default:
		return "image/png"
	}
}

func (s *Server) handleAPIHistory(w http.ResponseWriter, r *http.Request) {
	if s.db == nil {
		writeJSON(w, http.StatusOK, map[string]any{"actions": []any{}, "stats": map[string]any{}})
		return
	}
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 500 {
			limit = parsed
		}
	}
	toolName := r.URL.Query().Get("tool")
	actions, err := s.db.ListRecentActions(r.Context(), toolName, limit)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	stats, err := s.db.GetActionStats(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"actions": actions, "stats": stats})
}

func (s *Server) handleAPIDocsList(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"docs": docs.List()})
}

func (s *Server) handleAPIDocHTML(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	meta, err := docs.Get(name)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}
	rendered, err := docs.RenderHTML(meta.Name)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name":  meta.Name,
		"title": meta.Title,
		"html":  rendered,
	})
}

type dashboardActionRequest struct {
	Type      string   `json:"type"`
	Instance  string   `json:"instance,omitempty"`
	SceneName string   `json:"scene_name,omitempty"`
	InputName string   `json:"input_name,omitempty"`
	VolumeDB  *float64 `json:"volume_db,omitempty"`
	Enabled   *bool    `json:"enabled,omitempty"`
	RuleName  string   `json:"rule_name,omitempty"`
}

func (s *Server) handleAPIAction(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req dashboardActionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	inst := req.Instance
	if inst == "" && s.obsMgr != nil {
		inst = s.obsMgr.DefaultInstance()
	}

	var msg string
	var actErr error

	switch req.Type {
	case "set_scene":
		ctrl, canon, err := s.requireOBS(inst)
		if err != nil {
			actErr = err
		} else {
			inst = canon
			actErr = ctrl.SetCurrentScene(ctx, req.SceneName)
			msg = fmt.Sprintf("Switched scene to %q", req.SceneName)
		}
	case "set_preview_scene":
		ctrl, canon, err := s.requireOBS(inst)
		if err != nil {
			actErr = err
		} else {
			inst = canon
			actErr = ctrl.SetPreviewScene(ctx, req.SceneName)
			msg = fmt.Sprintf("Staged preview scene %q", req.SceneName)
		}
	case "trigger_transition":
		ctrl, canon, err := s.requireOBS(inst)
		if err != nil {
			actErr = err
		} else {
			inst = canon
			actErr = ctrl.TriggerTransition(ctx)
			msg = "Triggered Studio Mode transition"
		}
	case "toggle_studio_mode":
		ctrl, canon, err := s.requireOBS(inst)
		if err != nil {
			actErr = err
		} else if req.Enabled == nil {
			actErr = fmt.Errorf("enabled is required")
		} else {
			inst = canon
			actErr = ctrl.SetStudioMode(ctx, *req.Enabled)
			msg = fmt.Sprintf("Studio Mode set to %v", *req.Enabled)
		}
	case "start_recording":
		ctrl, canon, err := s.requireOBS(inst)
		if err != nil {
			actErr = err
		} else {
			inst = canon
			actErr = ctrl.StartRecording(ctx)
			msg = "Started recording"
		}
	case "stop_recording":
		ctrl, canon, err := s.requireOBS(inst)
		if err != nil {
			actErr = err
		} else {
			inst = canon
			var outPath string
			outPath, actErr = ctrl.StopRecording(ctx)
			msg = fmt.Sprintf("Stopped recording: %s", outPath)
		}
	case "toggle_mute":
		ctrl, canon, err := s.requireOBS(inst)
		if err != nil {
			actErr = err
		} else {
			inst = canon
			var muted bool
			muted, actErr = ctrl.ToggleInputMute(ctx, req.InputName)
			msg = fmt.Sprintf("%s muted=%v", req.InputName, muted)
		}
	case "set_volume":
		ctrl, canon, err := s.requireOBS(inst)
		if err != nil {
			actErr = err
		} else if req.VolumeDB == nil {
			actErr = fmt.Errorf("volume_db is required")
		} else {
			inst = canon
			actErr = ctrl.SetInputVolume(ctx, req.InputName, req.VolumeDB, nil)
			msg = fmt.Sprintf("%s volume set to %.1f dB", req.InputName, *req.VolumeDB)
		}
	case "toggle_rule":
		if s.db == nil || req.RuleName == "" || req.Enabled == nil {
			actErr = fmt.Errorf("rule_name and enabled are required")
		} else {
			rule, err := s.db.GetAutomationRuleByName(ctx, req.RuleName)
			if err != nil {
				actErr = err
			} else if err := s.db.SetAutomationRuleEnabled(ctx, rule.ID, *req.Enabled); err != nil {
				actErr = err
			} else {
				if s.automation != nil {
					_ = s.automation.ReloadRules(ctx)
				}
				msg = fmt.Sprintf("Rule %q enabled=%v", req.RuleName, *req.Enabled)
			}
		}
	case "trigger_rule":
		if s.automation == nil || req.RuleName == "" {
			actErr = fmt.Errorf("automation engine unavailable or rule_name empty")
		} else {
			res, err := s.automation.ExecuteRuleByName(ctx, req.RuleName, nil)
			if err != nil {
				actErr = err
			} else {
				msg = fmt.Sprintf("Triggered rule %q (%s)", req.RuleName, res.Status)
			}
		}
	default:
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("unknown action type %q", req.Type))
		return
	}

	if s.db != nil {
		inJSON, _ := json.Marshal(req)
		_, _ = s.db.RecordAction(context.Background(), storage.ActionRecord{
			Instance:   inst,
			Action:     req.Type,
			ToolName:   "web_ui",
			Input:      string(inJSON),
			Output:     msg,
			Success:    actErr == nil,
			DurationMs: time.Since(start).Milliseconds(),
		})
	}

	if actErr != nil {
		writeJSONError(w, http.StatusBadGateway, actErr.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": msg})
}

func (s *Server) requireOBS(instance string) (obs.Controller, string, error) {
	if s.obsMgr == nil {
		return nil, "", fmt.Errorf("OBS manager unavailable")
	}
	ctrl, name, err := s.obsMgr.Get(instance)
	if err != nil {
		return nil, "", err
	}
	if !ctrl.IsConnected() {
		return nil, name, fmt.Errorf("OBS instance %q is disconnected", name)
	}
	return ctrl, name, nil
}

// handleAPIEventsSSE streams real-time OBS EventBus notifications over Server-Sent Events.
func (s *Server) handleAPIEventsSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	// Emit initial connected hello so EventSource.onopen triggers immediately.
	_, _ = fmt.Fprintf(w, "event: connected\ndata: {\"version\":%q}\n\n", buildinfo.Version)
	flusher.Flush()

	var ch <-chan obs.Event
	var unsub func()
	if s.obsMgr != nil && s.obsMgr.Bus() != nil {
		ch, unsub = s.obsMgr.Bus().Subscribe(64)
		defer unsub()
	}

	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			_, _ = fmt.Fprint(w, ": heartbeat\n\n")
			flusher.Flush()
		case ev, open := <-ch:
			if !open {
				return
			}
			payload, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			_, _ = fmt.Fprintf(w, "data: %s\n\n", payload)
			flusher.Flush()
		}
	}
}

// --- Secure Local /setup Page (MCP 2026-07-28 URL-Mode Elicitation Target) ---

var setupPageTmpl = template.Must(template.New("setup").Parse(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8"/>
  <meta name="viewport" content="width=device-width,initial-scale=1"/>
  <title>Connect OBS Studio — agentic-obs</title>
  <link rel="icon" href="/favicon.svg" type="image/svg+xml" />
  <meta name="theme-color" content="#090a0b"/>
  <style>
    * { box-sizing:border-box; }
    body { margin:0; font-family:system-ui,sans-serif; background:#090a0b; color:#f7f5ef; color-scheme:dark; display:grid; place-items:center; min-height:100vh; padding:16px; }
    .card { width:100%; max-width:460px; background:#141517; border:1px solid #36373a; border-radius:14px; padding:clamp(18px,5vw,32px); }
    .brand { display:block; width:min(190px,100%); margin-bottom:24px; }
    h1 { margin:0 0 6px; font-size:22px; letter-spacing:-.03em; }
    p.sub { margin:0 0 18px; font-size:13px; color:#adaeaf; line-height:1.5; }
    label { display:block; font-size:12px; margin:14px 0 5px; font-weight:600; }
    input, select { width:100%; padding:10px; border-radius:6px; border:1px solid #47484a; background:#090a0b; color:#f7f5ef; font-size:14px; }
    :focus-visible { outline:2px solid #ff806c; outline-offset:2px; }
    button { margin-top:20px; width:100%; padding:12px; border-radius:6px; border:0; background:#ff4028; color:#090a0b; font-weight:700; font-size:14px; cursor:pointer; }
    button:hover { background:#ff806c; }
    .banner { padding:10px 12px; border-radius:8px; font-size:13px; margin-bottom:14px; }
    .ok { background:rgba(20,184,166,.15); border:1px solid rgba(20,184,166,.4); color:#5eead4; }
    .err { background:#ff402818; border:1px solid #ff402866; color:#ff806c; }
    .foot { margin-top:18px; font:11px ui-monospace,monospace; color:#adaeaf; text-align:center; }
    a { color:#5eead4; text-decoration:none; }
  </style>
</head>
<body>
  <div class="card">
    <img class="brand" src="/logo.svg" alt="agentic-obs" />
    <h1>Connect OBS Studio</h1>
    <p class="sub">Enter the details from Tools → WebSocket Server Settings in OBS. This form sends your password directly to the local server, outside the MCP conversation.</p>
    {{if .Saved}}<div class="banner ok">Saved instance <strong>{{.Instance}}</strong> ({{.Host}}:{{.Port}}) and triggered reconnect. You can close this tab or <a href="/">open the Studio Dashboard</a>.</div>{{end}}
    {{if .Error}}<div class="banner err">{{.Error}}</div>{{end}}
    <form method="POST" action="/setup">
      <label for="instance">Instance Name</label>
      <input id="instance" name="instance" value="{{.Instance}}" required />
      <label for="host">OBS WebSocket Host</label>
      <input id="host" name="host" value="{{.Host}}" required />
      <label for="port">OBS WebSocket Port</label>
      <input id="port" name="port" type="number" min="1" max="65535" value="{{.Port}}" required />
      <label for="scheme">Scheme</label>
      <select id="scheme" name="scheme">
        <option value="ws" {{if eq .Scheme "ws"}}selected{{end}}>ws (local/LAN)</option>
        <option value="wss" {{if eq .Scheme "wss"}}selected{{end}}>wss (TLS)</option>
      </select>
      <label for="password">OBS WebSocket Password (leave blank if auth disabled)</label>
      <input id="password" name="password" type="password" autocomplete="current-password" placeholder="Stored in OS Keyring" />
      <button type="submit">Save to OS Keyring &amp; Connect</button>
    </form>
    <div class="foot">agentic-obs {{.Version}} · MCP 2026-07-28</div>
  </div>
</body>
</html>`))

type setupViewData struct {
	Instance string
	Host     string
	Port     int
	Scheme   string
	Saved    bool
	Error    string
	Version  string
}

func (s *Server) handleSetupForm(w http.ResponseWriter, r *http.Request) {
	inst := r.URL.Query().Get("instance")
	if inst == "" {
		inst = s.cfg.OBS.DefaultInstance
	}
	ic, ok := s.cfg.OBS.Instances[inst]
	if !ok {
		ic = config.InstanceConfig{Host: "127.0.0.1", Port: 4455, Scheme: "ws", UseKeyring: true}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = setupPageTmpl.Execute(w, setupViewData{
		Instance: inst,
		Host:     ic.Host,
		Port:     ic.Port,
		Scheme:   ic.Scheme,
		Version:  buildinfo.Version,
	})
}

func (s *Server) handleSetupSubmit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form data", http.StatusBadRequest)
		return
	}

	inst := strings.TrimSpace(r.FormValue("instance"))
	host := strings.TrimSpace(r.FormValue("host"))
	scheme := strings.TrimSpace(r.FormValue("scheme"))
	password := r.FormValue("password")
	port, err := strconv.Atoi(strings.TrimSpace(r.FormValue("port")))

	data := setupViewData{
		Instance: inst,
		Host:     host,
		Port:     port,
		Scheme:   scheme,
		Version:  buildinfo.Version,
	}

	if inst == "" || host == "" || err != nil || port < 1 || port > 65535 || (scheme != "ws" && scheme != "wss") {
		data.Error = "Please enter a valid instance name, host, port (1–65535), and scheme (ws/wss)."
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusBadRequest)
		_ = setupPageTmpl.Execute(w, data)
		return
	}

	// Store password securely in OS keyring (or clear if empty).
	if s.secrets != nil {
		if password != "" {
			if err := s.secrets.Set(config.KeyringUserForInstance(inst), password); err != nil {
				s.logger.Warn("failed saving password to keyring; keeping in-memory only", "instance", inst, "error", err)
			}
		} else {
			_ = s.secrets.Delete(config.KeyringUserForInstance(inst))
		}
	}

	s.mu.Lock()
	if s.cfg.OBS.Instances == nil {
		s.cfg.OBS.Instances = make(map[string]config.InstanceConfig)
	}
	s.cfg.OBS.Instances[inst] = config.InstanceConfig{
		Host:       host,
		Port:       port,
		Scheme:     scheme,
		Password:   password,
		UseKeyring: true,
	}
	cfgSnapshot := s.cfg.Clone()
	s.mu.Unlock()

	if s.configPath != "" {
		if err := config.Save(s.configPath, cfgSnapshot, s.secrets); err != nil {
			s.logger.Warn("failed persisting updated config.toml", "path", s.configPath, "error", err)
		}
	}

	if s.obsMgr != nil {
		if err := s.obsMgr.UpsertInstance(inst, obs.ClientOptions{
			Host:            host,
			Port:            port,
			Scheme:          scheme,
			Password:        password,
			ResponseTimeout: cfgSnapshot.OBS.ResponseTimeout.Duration,
			WriteTimeout:    cfgSnapshot.OBS.WriteTimeout.Duration,
		}); err != nil {
			data.Error = fmt.Sprintf("Saved credentials, but supervisor restart failed: %v", err)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusInternalServerError)
			_ = setupPageTmpl.Execute(w, data)
			return
		}
	}

	data.Saved = true
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = setupPageTmpl.Execute(w, data)
}

func (s *Server) spaHandler() http.Handler {
	dist := DistFS()
	fileServer := http.FileServer(http.FS(dist))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeJSONError(w, http.StatusNotFound, "API endpoint not found")
			return
		}
		clean := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if clean == "" || clean == "." {
			clean = "index.html"
		}
		if _, err := fs.Stat(dist, clean); err == nil {
			fileServer.ServeHTTP(w, r)
			return
		}
		// SPA client-side route fallback -> index.html
		indexBytes, err := fs.ReadFile(dist, "index.html")
		if err != nil {
			http.Error(w, "web dashboard assets not built", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(indexBytes)
	})
}
