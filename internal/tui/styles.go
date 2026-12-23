// Package tui provides the Charm v2 live terminal dashboard and interactive
// onboarding wizard for agentic-obs v2.
package tui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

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

	accent := ld(lipgloss.Color("#E11D48"), lipgloss.Color("#FF4664"))
	teal := ld(lipgloss.Color("#0D9488"), lipgloss.Color("#14B8A6"))
	amber := ld(lipgloss.Color("#D97706"), lipgloss.Color("#F59E0B"))
	rose := ld(lipgloss.Color("#BE123C"), lipgloss.Color("#FB7185"))
	muted := ld(lipgloss.Color("#64748B"), lipgloss.Color("#8B9BB4"))
	text := ld(lipgloss.Color("#0F172A"), lipgloss.Color("#E6EDF3"))
	surface := ld(lipgloss.Color("#F1F5F9"), lipgloss.Color("#131926"))
	border := ld(lipgloss.Color("#CBD5E1"), lipgloss.Color("#253047"))
	onAccent := lipgloss.Color("#FFFFFF")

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
			Background(border).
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
