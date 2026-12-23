// Package tui provides the Charm v2 live terminal dashboard and interactive
// onboarding wizard for agentic-obs v2.
package tui

import (
	"image/color"

	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

// TerminalMark keeps the prompt and tally light together in plain text.
const TerminalMark = "❯●"

// Styles holds the Broadcast Control Room Lip Gloss v2 theme.
type Styles struct {
	IsDark bool

	Accent  color.Color
	Teal    color.Color
	Amber   color.Color
	Rose    color.Color
	Muted   color.Color
	Text    color.Color
	Surface color.Color
	Border  color.Color

	HeaderBar  lipgloss.Style
	TabActive  lipgloss.Style
	TabIdle    lipgloss.Style
	Card       lipgloss.Style
	CardActive lipgloss.Style
	Title      lipgloss.Style
	Label      lipgloss.Style
	Value      lipgloss.Style
	BadgeLive  lipgloss.Style
	BadgePrev  lipgloss.Style
	BadgeRec   lipgloss.Style
	BadgeMuted lipgloss.Style
	Selected   lipgloss.Style
	HelpBar    lipgloss.Style
	Toast      lipgloss.Style
}

// NewStyles constructs adaptive Broadcast Control Room styles for dark or light terminals.
func NewStyles(isDark bool) Styles {
	ld := lipgloss.LightDark(isDark)

	accent := ld(lipgloss.Color("#B82714"), lipgloss.Color("#FF4028"))
	teal := ld(lipgloss.Color("#0D9488"), lipgloss.Color("#2DD4BF"))
	amber := ld(lipgloss.Color("#D97706"), lipgloss.Color("#F59E0B"))
	rose := ld(lipgloss.Color("#B82714"), lipgloss.Color("#FF806C"))
	muted := ld(lipgloss.Color("#58595B"), lipgloss.Color("#ADAEAF"))
	text := ld(lipgloss.Color("#090A0B"), lipgloss.Color("#F7F5EF"))
	surface := ld(lipgloss.Color("#F7F5EF"), lipgloss.Color("#141517"))
	border := ld(lipgloss.Color("#D6D5D1"), lipgloss.Color("#36373A"))
	onAccent := ld(lipgloss.Color("#F7F5EF"), lipgloss.Color("#090A0B"))

	return Styles{
		IsDark:  isDark,
		Accent:  accent,
		Teal:    teal,
		Amber:   amber,
		Rose:    rose,
		Muted:   muted,
		Text:    text,
		Surface: surface,
		Border:  border,

		HeaderBar: lipgloss.NewStyle().
			Background(surface).
			Foreground(text).
			Padding(0, 1).
			Bold(true),

		TabActive: lipgloss.NewStyle().
			Background(accent).
			Foreground(onAccent).
			Padding(0, 1).
			Bold(true),

		TabIdle: lipgloss.NewStyle().
			Foreground(muted).
			Padding(0, 1),

		Card: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(border).
			Padding(0, 1),

		CardActive: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(accent).
			Padding(0, 1),

		Title: lipgloss.NewStyle().
			Foreground(text).
			Bold(true),

		Label: lipgloss.NewStyle().
			Foreground(muted),

		Value: lipgloss.NewStyle().
			Foreground(text).
			Bold(true),

		BadgeLive: lipgloss.NewStyle().
			Background(accent).
			Foreground(onAccent).
			Padding(0, 1).
			Bold(true),

		BadgePrev: lipgloss.NewStyle().
			Background(teal).
			Foreground(lipgloss.Color("#042F2E")).
			Padding(0, 1).
			Bold(true),

		BadgeRec: lipgloss.NewStyle().
			Background(amber).
			Foreground(lipgloss.Color("#1C1917")).
			Padding(0, 1).
			Bold(true),

		BadgeMuted: lipgloss.NewStyle().
			Background(surface).
			Foreground(muted).
			Padding(0, 1),

		Selected: lipgloss.NewStyle().
			Foreground(accent).
			Bold(true),

		HelpBar: lipgloss.NewStyle().
			Foreground(muted).
			Padding(0, 1),

		Toast: lipgloss.NewStyle().
			Foreground(teal).
			Bold(true),
	}
}

func setupTheme(isDark bool) *huh.Styles {
	s := NewStyles(isDark)
	t := huh.ThemeBase(isDark)
	t.Group.Title = s.Selected
	for _, fields := range []*huh.FieldStyles{&t.Focused, &t.Blurred} {
		fields.Title = s.Title
		fields.Description = s.Label
		fields.ErrorMessage = s.Selected
		fields.SelectedOption = s.Selected
		fields.SelectSelector = fields.SelectSelector.Foreground(s.Accent)
		fields.TextInput.Prompt = fields.TextInput.Prompt.Foreground(s.Accent)
		fields.FocusedButton = s.TabActive.MarginRight(1)
		fields.BlurredButton = s.TabIdle.MarginRight(1)
		fields.Next = fields.FocusedButton
	}
	t.Focused.Base = t.Focused.Base.BorderForeground(s.Accent)
	return t
}
