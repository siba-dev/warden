// Package theme holds warden's colours and the few drawing helpers every screen shares.
// Values come from the design system (rich and layered, warm palette); screens never use a hex value.
package theme

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

type Theme struct {
	Ink, Muted, Accent, OnAccent, Gold, Raised, Success, Danger, Info color.Color
}

// New picks the light or dark variant; isDark comes from the terminal's background.
func New(isDark bool) Theme {
	ld, c := lipgloss.LightDark(isDark), lipgloss.Color
	return Theme{
		Ink:      ld(c("#2a2118"), c("#ece4d8")),
		Muted:    ld(c("#665c50"), c("#a89f91")),
		Accent:   ld(c("#a8481f"), c("#e8946b")),
		OnAccent: ld(c("#faf6ef"), c("#1c1a17")),
		Gold:     ld(c("#7d5200"), c("#e3b95f")),
		Raised:   ld(c("#e4dbc9"), c("#322e28")),
		Success:  ld(c("#2b6a27"), c("#8fc47e")),
		Danger:   ld(c("#a8221a"), c("#f08474")),
		Info:     ld(c("#1d5a86"), c("#85b7da")), // informational notices; the only blue in warden
	}
}

func (t Theme) fg(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }

func (t Theme) Dim(s string) string      { return t.fg(t.Muted).Render(s) }
func (t Theme) Bold(s string) string     { return lipgloss.NewStyle().Bold(true).Render(s) }
func (t Theme) OK(s string) string       { return t.fg(t.Success).Render(s) }
func (t Theme) Err(s string) string      { return t.fg(t.Danger).Render(s) }
func (t Theme) Notice(s string) string   { return t.fg(t.Info).Render(s) }
func (t Theme) Warn(s string) string     { return t.fg(t.Gold).Render(s) }
func (t Theme) Accented(s string) string { return t.fg(t.Accent).Render(s) }

// fit truncates or pads s to exactly w cells.
func fit(s string, w int) string {
	s = lipgloss.NewStyle().MaxWidth(w).Render(s)
	return s + strings.Repeat(" ", max(w-lipgloss.Width(s), 0))
}

// Row is the selected-row treatment: tinted, bold, accent text, w cells wide.
func (t Theme) Row(s string, w int) string {
	return lipgloss.NewStyle().Background(t.Raised).Foreground(t.Accent).Bold(true).Render(fit(s, w))
}

// Button is a filled accent label, used for the primary action.
func (t Theme) Button(s string) string {
	return lipgloss.NewStyle().Background(t.Accent).Foreground(t.OnAccent).Bold(true).Render(s)
}

// Choice is one option of a dialog: a key chip plus a label in colour c.
// Focused, it is a filled button with the key inverted inside it; otherwise a raised chip beside the label.
func (t Theme) Choice(key, label string, focused bool, c color.Color) string {
	if focused {
		k := lipgloss.NewStyle().Background(t.OnAccent).Foreground(c).Bold(true).Render(" " + key + " ")
		return k + lipgloss.NewStyle().Background(c).Foreground(t.OnAccent).Bold(true).Render(" "+label+" ")
	}
	k := lipgloss.NewStyle().Background(t.Raised).Foreground(t.Ink).Bold(true).Render(" " + key + " ")
	return k + t.fg(c).Render(" "+label+" ")
}

// Gradient paints s from accent to gold, one colour per rune.
func (t Theme) Gradient(s string, bg bool) string {
	rs := []rune(s)
	if len(rs) == 0 {
		return ""
	}
	cols := lipgloss.Blend1D(len(rs), t.Accent, t.Gold)
	var b strings.Builder
	for i, r := range rs {
		st := lipgloss.NewStyle().Bold(true)
		if bg {
			st = st.Background(cols[i]).Foreground(t.OnAccent)
		} else {
			st = st.Foreground(cols[i])
		}
		b.WriteString(st.Render(string(r)))
	}
	return b.String()
}

// Chip is the title chip.
func (t Theme) Chip(s string) string { return t.Gradient(" "+s+" ", true) }

// Mark is the first-run wordmark.
func (t Theme) Mark() string {
	lines := []string{"╦ ╦╔═╗╦═╗╔╦╗╔═╗╔╗╔", "║║║╠═╣╠╦╝ ║║║╣ ║║║", "╚╩╝╩ ╩╩╚══╩╝╚═╝╝╚╝"}
	for i, l := range lines {
		lines[i] = t.Gradient(l, false)
	}
	return strings.Join(lines, "\n")
}

// Keys renders key help as chips: pairs of (key, description).
func (t Theme) Keys(pairs ...[2]string) string {
	chip := lipgloss.NewStyle().Background(t.Raised).Foreground(t.Ink)
	out := make([]string, len(pairs))
	for i, p := range pairs {
		out[i] = chip.Render(" "+p[0]+" ") + t.Dim(" "+p[1])
	}
	return strings.Join(out, "  ")
}

// Frame draws a rounded, titled box inner cells wide. head lines sit above a divider; pass nil for none.
// Every line is truncated or padded to inner, so the border can never misalign.
func (t Theme) Frame(title string, inner int, head, body []string) string {
	b := t.fg(t.Accent)
	label := " " + title + " "
	top := b.Render("╭─") + t.fg(t.Gold).Bold(true).Render(label) +
		b.Render(strings.Repeat("─", max(inner-1-lipgloss.Width(label), 0))+"╮")
	out := []string{top}
	row := func(l string) { out = append(out, b.Render("│")+fit(l, inner)+b.Render("│")) }
	for _, l := range head {
		row(l)
	}
	if len(head) > 0 {
		out = append(out, b.Render("├"+strings.Repeat("─", inner)+"┤"))
	}
	for _, l := range body {
		row(l)
	}
	out = append(out, b.Render("╰"+strings.Repeat("─", inner)+"╯"))
	return strings.Join(out, "\n")
}
