package tui

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/ironystock/agentic-obs/v2/internal/automation"
	"github.com/ironystock/agentic-obs/v2/internal/buildinfo"
	"github.com/ironystock/agentic-obs/v2/internal/config"
	"github.com/ironystock/agentic-obs/v2/internal/docs"
	"github.com/ironystock/agentic-obs/v2/internal/obs"
	"github.com/ironystock/agentic-obs/v2/internal/storage"
)

type tabID int

const (
	tabStudio tabID = iota
	tabAudio
	tabAutomation
	tabActivity
	tabDocs
	tabCount
)

var tabLabels = []string{"1 Studio", "2 Audio", "3 Automation", "4 Activity", "5 Docs"}

// Options configures the live Charm v2 TUI dashboard.
type Options struct {
	Config     *config.Config
	OBSMgr     *obs.Manager
	DB         *storage.DB
	Automation *automation.Engine
}

type tickMsg time.Time

type snapshotMsg struct {
	instance       string
	status         *obs.OBSStatus
	scenes         []string
	currentProgram string
	currentPreview string
	studioMode     bool
	audio          []obs.AudioInput
	rules          []*storage.AutomationRule
	executions     []storage.RuleExecution
	history        []storage.ActionRecord
	stats          *storage.ActionStats
	err            error
}

type actionResultMsg struct {
	message string
	err     error
}

type docLoadedMsg struct {
	index   int
	title   string
	content string
	err     error
}

// Model implements the Charm v2 Bubble Tea live Broadcast Control Room dashboard.
type Model struct {
	opts   Options
	styles Styles

	width  int
	height int

	activeTab tabID
	instances []string
	instIdx   int

	spin spinner.Model
	vp   viewport.Model

	// Live state snapshot
	status         *obs.OBSStatus
	scenes         []string
	currentProgram string
	currentPreview string
	studioMode     bool
	audio          []obs.AudioInput
	rules          []*storage.AutomationRule
	executions     []storage.RuleExecution
	history        []storage.ActionRecord
	stats          *storage.ActionStats

	// Selection cursors per tab
	sceneCursor int
	audioCursor int
	ruleCursor  int

	// Embedded canonical docs state
	docCatalog []docs.Doc
	docIdx     int
	docTitle   string

	toast   string
	lastErr string
	loaded  bool
}

// NewModel constructs a Bubble Tea v2 Model wired to live OBS, storage, and automation services.
func NewModel(opts Options) *Model {
	if opts.Config == nil {
		opts.Config = config.Default()
	}
	styles := NewStyles(true)

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(styles.Accent)

	vp := viewport.New(viewport.WithWidth(80), viewport.WithHeight(20))
	vp.SoftWrap = true

	var instances []string
	if opts.OBSMgr != nil {
		instances = opts.OBSMgr.Names()
	}
	if len(instances) == 0 {
		instances = []string{opts.Config.OBS.DefaultInstance}
	}

	return &Model{
		opts:       opts,
		styles:     styles,
		width:      100,
		height:     30,
		instances:  instances,
		spin:       sp,
		vp:         vp,
		docCatalog: docs.List(),
	}
}

// Run launches the full-screen Charm v2 TUI dashboard until the user quits or ctx is cancelled.
func Run(ctx context.Context, opts Options) error {
	m := NewModel(opts)
	p := tea.NewProgram(m, tea.WithContext(ctx))
	_, err := p.Run()
	return err
}

// Init kicks off the spinner, periodic live polling, initial OBS snapshot, and initial doc render.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		m.spin.Tick,
		m.refreshCmd(),
		m.loadDocCmd(0),
		scheduleTick(),
	)
}

func scheduleTick() tea.Cmd {
	return tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (m *Model) currentInstance() string {
	if len(m.instances) == 0 {
		return config.DefaultInstanceName
	}
	if m.instIdx < 0 || m.instIdx >= len(m.instances) {
		m.instIdx = 0
	}
	return m.instances[m.instIdx]
}

// Update handles keyboard controls, terminal resize, theme changes, and live async snapshots.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		vpW := max(40, msg.Width-4)
		vpH := max(8, msg.Height-10)
		m.vp.SetWidth(vpW)
		m.vp.SetHeight(vpH)
		return m, m.loadDocCmd(m.docIdx)

	case tea.BackgroundColorMsg:
		m.styles = NewStyles(msg.IsDark())
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case tickMsg:
		return m, tea.Batch(m.refreshCmd(), scheduleTick())

	case snapshotMsg:
		m.loaded = true
		if msg.err != nil {
			m.lastErr = msg.err.Error()
		} else {
			m.lastErr = ""
		}
		m.status = msg.status
		m.scenes = msg.scenes
		m.currentProgram = msg.currentProgram
		m.currentPreview = msg.currentPreview
		m.studioMode = msg.studioMode
		m.audio = msg.audio
		m.rules = msg.rules
		m.executions = msg.executions
		m.history = msg.history
		m.stats = msg.stats
		m.clampCursors()
		return m, nil

	case actionResultMsg:
		if msg.err != nil {
			m.toast = "Error: " + msg.err.Error()
		} else {
			m.toast = msg.message
		}
		return m, m.refreshCmd()

	case docLoadedMsg:
		if msg.err == nil {
			m.docIdx = msg.index
			m.docTitle = msg.title
			m.vp.SetContent(msg.content)
			m.vp.GotoTop()
		}
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}

	if m.activeTab == tabDocs {
		var cmd tea.Cmd
		m.vp, cmd = m.vp.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	switch k {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "1":
		m.activeTab = tabStudio
		return m, nil
	case "2":
		m.activeTab = tabAudio
		return m, nil
	case "3":
		m.activeTab = tabAutomation
		return m, nil
	case "4":
		m.activeTab = tabActivity
		return m, nil
	case "5":
		m.activeTab = tabDocs
		return m, nil
	case "tab":
		m.activeTab = (m.activeTab + 1) % tabCount
		return m, nil
	case "shift+tab":
		m.activeTab = (m.activeTab - 1 + tabCount) % tabCount
		return m, nil
	case "[":
		if len(m.instances) > 1 {
			m.instIdx = (m.instIdx - 1 + len(m.instances)) % len(m.instances)
			m.toast = "Switched instance → " + m.currentInstance()
			return m, m.refreshCmd()
		}
	case "]":
		if len(m.instances) > 1 {
			m.instIdx = (m.instIdx + 1) % len(m.instances)
			m.toast = "Switched instance → " + m.currentInstance()
			return m, m.refreshCmd()
		}
	case "R":
		m.toast = "Refreshing..."
		return m, m.refreshCmd()
	}

	switch m.activeTab {
	case tabStudio:
		return m.handleStudioKey(k)
	case tabAudio:
		return m.handleAudioKey(k)
	case tabAutomation:
		return m.handleAutomationKey(k)
	case tabDocs:
		switch k {
		case "left", "h":
			if len(m.docCatalog) > 0 {
				next := (m.docIdx - 1 + len(m.docCatalog)) % len(m.docCatalog)
				return m, m.loadDocCmd(next)
			}
		case "right", "l":
			if len(m.docCatalog) > 0 {
				next := (m.docIdx + 1) % len(m.docCatalog)
				return m, m.loadDocCmd(next)
			}
		default:
			var cmd tea.Cmd
			m.vp, cmd = m.vp.Update(msg)
			return m, cmd
		}
	}
	return m, nil
}

func (m *Model) handleStudioKey(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "up", "k":
		if m.sceneCursor > 0 {
			m.sceneCursor--
		}
	case "down", "j":
		if m.sceneCursor < len(m.scenes)-1 {
			m.sceneCursor++
		}
	case "enter":
		if m.sceneCursor >= 0 && m.sceneCursor < len(m.scenes) {
			name := m.scenes[m.sceneCursor]
			return m, m.runOBSAction(fmt.Sprintf("Switched live scene → %s", name), func(ctx context.Context, c obs.Controller) error {
				return c.SetCurrentScene(ctx, name)
			})
		}
	case "p":
		if m.sceneCursor >= 0 && m.sceneCursor < len(m.scenes) {
			name := m.scenes[m.sceneCursor]
			return m, m.runOBSAction(fmt.Sprintf("Staged preview → %s", name), func(ctx context.Context, c obs.Controller) error {
				return c.SetPreviewScene(ctx, name)
			})
		}
	case "t":
		return m, m.runOBSAction("Triggered Studio Mode transition", func(ctx context.Context, c obs.Controller) error {
			return c.TriggerTransition(ctx)
		})
	case "s":
		next := !m.studioMode
		return m, m.runOBSAction(fmt.Sprintf("Studio Mode → %v", next), func(ctx context.Context, c obs.Controller) error {
			return c.SetStudioMode(ctx, next)
		})
	case "r":
		if m.status != nil && m.status.Recording {
			return m, m.runOBSAction("Stopped recording", func(ctx context.Context, c obs.Controller) error {
				_, err := c.StopRecording(ctx)
				return err
			})
		}
		return m, m.runOBSAction("Started recording", func(ctx context.Context, c obs.Controller) error {
			return c.StartRecording(ctx)
		})
	}
	return m, nil
}

func (m *Model) handleAudioKey(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "up", "k":
		if m.audioCursor > 0 {
			m.audioCursor--
		}
	case "down", "j":
		if m.audioCursor < len(m.audio)-1 {
			m.audioCursor++
		}
	case "m", " ":
		if m.audioCursor >= 0 && m.audioCursor < len(m.audio) {
			ch := m.audio[m.audioCursor]
			return m, m.runOBSAction(fmt.Sprintf("Toggled mute: %s", ch.Name), func(ctx context.Context, c obs.Controller) error {
				_, err := c.ToggleInputMute(ctx, ch.Name)
				return err
			})
		}
	case "+", "=", "right", "l":
		if m.audioCursor >= 0 && m.audioCursor < len(m.audio) {
			ch := m.audio[m.audioCursor]
			nextDB := math.Min(0, ch.VolumeDB+3.0)
			return m, m.runOBSAction(fmt.Sprintf("%s → %.1f dB", ch.Name, nextDB), func(ctx context.Context, c obs.Controller) error {
				return c.SetInputVolume(ctx, ch.Name, &nextDB, nil)
			})
		}
	case "-", "_", "left", "h":
		if m.audioCursor >= 0 && m.audioCursor < len(m.audio) {
			ch := m.audio[m.audioCursor]
			nextDB := math.Max(-100, ch.VolumeDB-3.0)
			return m, m.runOBSAction(fmt.Sprintf("%s → %.1f dB", ch.Name, nextDB), func(ctx context.Context, c obs.Controller) error {
				return c.SetInputVolume(ctx, ch.Name, &nextDB, nil)
			})
		}
	}
	return m, nil
}

func (m *Model) handleAutomationKey(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "up", "k":
		if m.ruleCursor > 0 {
			m.ruleCursor--
		}
	case "down", "j":
		if m.ruleCursor < len(m.rules)-1 {
			m.ruleCursor++
		}
	case " ":
		if m.ruleCursor >= 0 && m.ruleCursor < len(m.rules) && m.opts.DB != nil {
			rule := m.rules[m.ruleCursor]
			next := !rule.Enabled
			return m, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if err := m.opts.DB.SetAutomationRuleEnabled(ctx, rule.ID, next); err != nil {
					return actionResultMsg{err: err}
				}
				if m.opts.Automation != nil {
					_ = m.opts.Automation.ReloadRules(ctx)
				}
				return actionResultMsg{message: fmt.Sprintf("Rule %q enabled=%v", rule.Name, next)}
			}
		}
	case "enter":
		if m.ruleCursor >= 0 && m.ruleCursor < len(m.rules) && m.opts.Automation != nil {
			rule := m.rules[m.ruleCursor]
			return m, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				res, err := m.opts.Automation.ExecuteRuleByName(ctx, rule.Name, nil)
				if err != nil {
					return actionResultMsg{err: err}
				}
				return actionResultMsg{message: fmt.Sprintf("Triggered %q (%s)", rule.Name, res.Status)}
			}
		}
	}
	return m, nil
}

func (m *Model) clampCursors() {
	if m.sceneCursor >= len(m.scenes) {
		m.sceneCursor = max(0, len(m.scenes)-1)
	}
	if m.audioCursor >= len(m.audio) {
		m.audioCursor = max(0, len(m.audio)-1)
	}
	if m.ruleCursor >= len(m.rules) {
		m.ruleCursor = max(0, len(m.rules)-1)
	}
}

func (m *Model) runOBSAction(successMsg string, fn func(context.Context, obs.Controller) error) tea.Cmd {
	inst := m.currentInstance()
	return func() tea.Msg {
		if m.opts.OBSMgr == nil {
			return actionResultMsg{err: fmt.Errorf("OBS manager unavailable")}
		}
		ctrl, _, err := m.opts.OBSMgr.Get(inst)
		if err != nil {
			return actionResultMsg{err: err}
		}
		if !ctrl.IsConnected() {
			return actionResultMsg{err: fmt.Errorf("OBS instance %q is disconnected", inst)}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := fn(ctx, ctrl); err != nil {
			return actionResultMsg{err: err}
		}
		return actionResultMsg{message: successMsg}
	}
}

func (m *Model) refreshCmd() tea.Cmd {
	inst := m.currentInstance()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()

		snap := snapshotMsg{instance: inst}
		if m.opts.OBSMgr != nil {
			if ctrl, _, err := m.opts.OBSMgr.Get(inst); err == nil {
				if st, err := ctrl.GetOBSStatus(ctx); err == nil {
					snap.status = st
				}
				if ctrl.IsConnected() {
					scenes, prog, prev, err := ctrl.GetSceneList(ctx, "")
					if err == nil {
						snap.scenes = scenes
						snap.currentProgram = prog
						snap.currentPreview = prev
					}
					snap.studioMode, _ = ctrl.GetStudioMode(ctx)
					if audio, err := ctrl.ListAudioInputs(ctx); err == nil {
						snap.audio = audio
					}
				}
			}
		}

		if m.opts.DB != nil {
			snap.rules, _ = m.opts.DB.ListAutomationRules(ctx, false)
			snap.executions, _ = m.opts.DB.ListRuleExecutions(ctx, 0, 10)
			snap.history, _ = m.opts.DB.ListRecentActions(ctx, "", 15)
			snap.stats, _ = m.opts.DB.GetActionStats(ctx)
		}
		return snap
	}
}

func (m *Model) loadDocCmd(idx int) tea.Cmd {
	if len(m.docCatalog) == 0 {
		return nil
	}
	if idx < 0 || idx >= len(m.docCatalog) {
		idx = 0
	}
	doc := m.docCatalog[idx]
	width := max(50, m.width-6)
	return func() tea.Msg {
		rendered, err := docs.RenderTerminal(doc.Name, width)
		return docLoadedMsg{
			index:   idx,
			title:   doc.Title,
			content: rendered,
			err:     err,
		}
	}
}

// View renders the full Bubble Tea v2 terminal screen.
func (m *Model) View() tea.View {
	var b strings.Builder

	// Top Broadcast Header
	b.WriteString(m.renderHeader())
	b.WriteByte('\n')
	b.WriteString(m.renderTabs())
	b.WriteString("\n\n")

	// Main tab body
	switch m.activeTab {
	case tabStudio:
		b.WriteString(m.renderStudio())
	case tabAudio:
		b.WriteString(m.renderAudio())
	case tabAutomation:
		b.WriteString(m.renderAutomation())
	case tabActivity:
		b.WriteString(m.renderActivity())
	case tabDocs:
		b.WriteString(m.renderDocs())
	}

	b.WriteByte('\n')
	if m.toast != "" {
		b.WriteString(m.styles.Toast.Render("● " + m.toast))
		b.WriteByte('\n')
	}
	b.WriteString(m.renderFooter())

	v := tea.NewView(b.String())
	v.AltScreen = true
	v.WindowTitle = fmt.Sprintf("agentic-obs %s — %s", buildinfo.Version, m.currentInstance())
	return v
}

func (m *Model) renderHeader() string {
	inst := m.currentInstance()
	var connBadge string
	if m.status != nil && m.status.Connected {
		connBadge = m.styles.BadgePrev.Render("CONNECTED")
	} else {
		connBadge = m.styles.BadgeMuted.Render(m.spin.View() + " OFFLINE")
	}

	tally := ""
	if m.status != nil && m.status.Streaming {
		tally += " " + m.styles.BadgeLive.Render("ON AIR "+m.status.StreamingTime)
	}
	if m.status != nil && m.status.Recording {
		label := "REC " + m.status.RecordingTime
		if m.status.RecordingPaused {
			label = "REC PAUSED"
		}
		tally += " " + m.styles.BadgeRec.Render(label)
	}

	mark := m.styles.Selected.Background(m.styles.Surface).Render(TerminalMark)
	left := fmt.Sprintf("%s agentic-obs %s  │  OBS [%s]  %s%s", mark, buildinfo.Version, inst, connBadge, tally)
	return m.styles.HeaderBar.Width(max(60, m.width)).Render(left)
}

func (m *Model) renderTabs() string {
	parts := make([]string, len(tabLabels))
	for i, lbl := range tabLabels {
		if tabID(i) == m.activeTab {
			parts[i] = m.styles.TabActive.Render(lbl)
		} else {
			parts[i] = m.styles.TabIdle.Render(lbl)
		}
	}
	return strings.Join(parts, " ")
}

func (m *Model) renderStudio() string {
	var b strings.Builder

	// Telemetry strip
	fps, cpu, mem, prog := "—", "—", "—", "—"
	if m.status != nil && m.status.Connected {
		fps = fmt.Sprintf("%.1f fps (%.1fms)", m.status.FPS, m.status.FrameTimeMs)
		cpu = fmt.Sprintf("%.1f%%", m.status.CPUUsage)
		mem = fmt.Sprintf("%.0f MB", m.status.MemoryMB)
		prog = m.status.CurrentScene
	}
	metrics := m.styles.Card.Width(max(56, m.width-2)).Render(
		fmt.Sprintf("%s %s   │   %s %s   │   %s %s   │   %s %s   │   %s %v",
			m.styles.Label.Render("Program:"), m.styles.Value.Render(prog),
			m.styles.Label.Render("FPS:"), m.styles.Value.Render(fps),
			m.styles.Label.Render("CPU:"), m.styles.Value.Render(cpu),
			m.styles.Label.Render("RAM:"), m.styles.Value.Render(mem),
			m.styles.Label.Render("Studio Mode:"), m.studioMode,
		),
	)
	b.WriteString(metrics)
	b.WriteString("\n\n")

	// Interactive Scene list
	var sb strings.Builder
	sb.WriteString(m.styles.Title.Render(fmt.Sprintf("Scenes (%d)", len(m.scenes))))
	sb.WriteString("\n")
	if len(m.scenes) == 0 {
		sb.WriteString(m.styles.Label.Render("No OBS scenes loaded. Start OBS Studio with WebSocket v5 enabled or run `agentic-obs setup`."))
	} else {
		for i, name := range m.scenes {
			cursor := "  "
			line := name
			if i == m.sceneCursor {
				cursor = m.styles.Selected.Render("▸ ")
				line = m.styles.Selected.Render(name)
			}
			tag := ""
			if name == m.currentProgram {
				tag = " " + m.styles.BadgeLive.Render("PROGRAM")
			} else if name == m.currentPreview && m.studioMode {
				tag = " " + m.styles.BadgePrev.Render("PREVIEW")
			}
			sb.WriteString(cursor + line + tag + "\n")
		}
	}
	b.WriteString(m.styles.Card.Width(max(56, m.width-2)).Render(strings.TrimRight(sb.String(), "\n")))
	return b.String()
}

func (m *Model) renderAudio() string {
	var sb strings.Builder
	sb.WriteString(m.styles.Title.Render(fmt.Sprintf("Audio Mixer (%d inputs)", len(m.audio))))
	sb.WriteString("\n")
	if len(m.audio) == 0 {
		sb.WriteString(m.styles.Label.Render("No audio inputs detected on current OBS instance."))
	} else {
		for i, ch := range m.audio {
			cursor := "  "
			name := fmt.Sprintf("%-22s", truncate(ch.Name, 22))
			if i == m.audioCursor {
				cursor = m.styles.Selected.Render("▸ ")
				name = m.styles.Selected.Render(name)
			}
			muteTag := m.styles.BadgePrev.Render("OPEN ")
			if ch.Muted {
				muteTag = m.styles.BadgeLive.Render("MUTED")
			}
			barWidth := 20
			filled := int(math.Round((ch.VolumePercent / 100.0) * float64(barWidth)))
			filled = max(0, min(barWidth, filled))
			bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
			dbLabel := fmt.Sprintf("%6.1f dB", ch.VolumeDB)
			if ch.VolumeDB <= -99 {
				dbLabel = "  -∞ dB"
			}
			fmt.Fprintf(&sb, "%s%s %s  [%s] %s\n", cursor, name, muteTag, bar, dbLabel)
		}
	}
	return m.styles.Card.Width(max(56, m.width-2)).Render(strings.TrimRight(sb.String(), "\n"))
}

func (m *Model) renderAutomation() string {
	var sb strings.Builder
	sb.WriteString(m.styles.Title.Render(fmt.Sprintf("Automation Rules (%d)", len(m.rules))))
	sb.WriteString("\n")
	if len(m.rules) == 0 {
		sb.WriteString(m.styles.Label.Render("No automation rules configured. Create one via MCP `obs_automation`."))
	} else {
		for i, r := range m.rules {
			cursor := "  "
			name := r.Name
			if i == m.ruleCursor {
				cursor = m.styles.Selected.Render("▸ ")
				name = m.styles.Selected.Render(name)
			}
			state := m.styles.BadgeMuted.Render("OFF")
			if r.Enabled {
				state = m.styles.BadgePrev.Render("ON ")
			}
			fmt.Fprintf(&sb, "%s%s  %-24s  [%s]  runs=%d\n", cursor, state, truncate(name, 24), r.TriggerType, r.RunCount)
		}
	}
	if len(m.executions) > 0 {
		sb.WriteString("\n" + m.styles.Title.Render("Recent Executions") + "\n")
		for _, ex := range m.executions[:min(5, len(m.executions))] {
			fmt.Fprintf(&sb, "  %-22s  %-10s  %dms\n", truncate(ex.RuleName, 22), ex.Status, ex.DurationMs)
		}
	}
	return m.styles.Card.Width(max(56, m.width-2)).Render(strings.TrimRight(sb.String(), "\n"))
}

func (m *Model) renderActivity() string {
	var sb strings.Builder
	sb.WriteString(m.styles.Title.Render("MCP & Web Configuration"))
	sb.WriteString("\n")
	fmt.Fprintf(&sb, "  Transport: %s   │   Tool Profile: %s   │   Web: %s   │   MCP HTTP: %s/mcp\n",
		m.opts.Config.MCP.Transport,
		m.opts.Config.MCP.ToolProfile,
		m.opts.Config.Web.BaseURL(),
		m.opts.Config.Web.BaseURL(),
	)
	if m.stats != nil {
		fmt.Fprintf(&sb, "  Total Actions: %d (OK: %d, Err: %d, Avg: %.1fms)\n",
			m.stats.TotalActions, m.stats.SuccessfulActions, m.stats.FailedActions, m.stats.AvgDurationMs)
	}
	sb.WriteString("\n" + m.styles.Title.Render("Recent Action Audit Log") + "\n")
	if len(m.history) == 0 {
		sb.WriteString(m.styles.Label.Render("  No actions recorded yet."))
	} else {
		for _, h := range m.history[:min(10, len(m.history))] {
			okTag := "OK "
			if !h.Success {
				okTag = "ERR"
			}
			fmt.Fprintf(&sb, "  [%s] %-16s %-16s %4dms  (%s)\n",
				okTag, truncate(h.ToolName, 16), truncate(h.Action, 16), h.DurationMs, h.Instance)
		}
	}
	return m.styles.Card.Width(max(56, m.width-2)).Render(strings.TrimRight(sb.String(), "\n"))
}

func (m *Model) renderDocs() string {
	var headerParts []string
	for i, d := range m.docCatalog {
		if i == m.docIdx {
			headerParts = append(headerParts, m.styles.TabActive.Render(d.Title))
		} else {
			headerParts = append(headerParts, m.styles.TabIdle.Render(d.Title))
		}
	}
	return strings.Join(headerParts, " ") + "\n" + m.styles.Card.Render(m.vp.View())
}

func (m *Model) renderFooter() string {
	var hints string
	switch m.activeTab {
	case tabStudio:
		hints = "↑/↓ select • enter cut live • p preview • t transition • s studio mode • r record"
	case tabAudio:
		hints = "↑/↓ select • m mute • +/- ±3dB volume"
	case tabAutomation:
		hints = "↑/↓ select • space toggle • enter trigger"
	case tabDocs:
		hints = "←/→ switch doc • ↑/↓/pgup/pgdn scroll"
	default:
		hints = "1-5 tabs • tab next • [/] switch OBS instance • R refresh"
	}
	return m.styles.HelpBar.Render(hints + " • 1-5 tabs • q quit")
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 1 {
		return s[:maxLen]
	}
	return s[:maxLen-1] + "…"
}
