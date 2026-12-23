package tui

import (
	"context"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/ironystock/agentic-obs/v2/internal/automation"
	"github.com/ironystock/agentic-obs/v2/internal/config"
	"github.com/ironystock/agentic-obs/v2/internal/obs"
	"github.com/ironystock/agentic-obs/v2/internal/storage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTUILiveModelNavigationAndActions(t *testing.T) {
	ctx := context.Background()
	db, err := storage.Open(ctx, storage.Options{Path: filepath.Join(t.TempDir(), "tui.sqlite")})
	require.NoError(t, err)
	defer db.Close()

	bus := obs.NewEventBus()
	fake := obs.NewFakeController("default", bus)
	obsMgr := obs.NewManagerWithControllers("default", map[string]obs.Controller{"default": fake}, bus, nil)
	autoEng := automation.NewEngine(db, obsMgr, automation.Options{})

	m := NewModel(Options{
		Config:     config.Default(),
		OBSMgr:     obsMgr,
		DB:         db,
		Automation: autoEng,
	})

	// Resize + initial snapshot load
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m = updated.(*Model)

	snap := m.refreshCmd()()
	updated, _ = m.Update(snap)
	m = updated.(*Model)

	view := m.View()
	assert.True(t, view.AltScreen)
	assert.Contains(t, view.Content, TerminalMark)
	assert.Contains(t, view.Content, "CONNECTED")
	assert.Contains(t, view.Content, "Gaming")
	assert.Contains(t, view.Content, "60.0 fps")

	// Navigate to second scene and press Enter -> switches live OBS scene!
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = updated.(*Model)
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(*Model)
	require.NotNil(t, cmd)
	resMsg := cmd()
	updated, _ = m.Update(resMsg)
	m = updated.(*Model)
	assert.Contains(t, m.toast, "Switched live scene")

	// Switch to Audio tab ("2") and toggle mute ("m")
	updated, _ = m.Update(tea.KeyPressMsg{Code: '2', Text: "2"})
	m = updated.(*Model)
	assert.Contains(t, m.View().Content, "Audio Mixer")
	assert.Contains(t, m.View().Content, "Mic/Aux")

	updated, cmd = m.Update(tea.KeyPressMsg{Code: 'm', Text: "m"})
	m = updated.(*Model)
	require.NotNil(t, cmd)
	resMsg = cmd()
	updated, _ = m.Update(resMsg)
	m = updated.(*Model)
	assert.Contains(t, m.toast, "Toggled mute")

	// Switch to Docs tab ("5") and render Glamour v2 doc
	updated, _ = m.Update(tea.KeyPressMsg{Code: '5', Text: "5"})
	m = updated.(*Model)
	docMsg := m.loadDocCmd(0)()
	updated, _ = m.Update(docMsg)
	m = updated.(*Model)
	assert.NotEmpty(t, m.docTitle)
	assert.Contains(t, m.View().Content, "Overview")
}

func TestClientConfigSnippet(t *testing.T) {
	cfg := config.Default()
	snippet := ClientConfigSnippet(cfg)
	assert.Contains(t, snippet, `"agentic-obs"`)
	assert.Contains(t, snippet, "/.well-known/mcp/server-card.json")
}
