// Package theme holds warden's colours and the few drawing helpers every screen shares.
// Values come from the design system (rich and layered, warm palette); screens never use a hex value.
package theme

import (
	"image/color"
	"slices"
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
func (t Theme) Keys(pairs ...[2]string) string { return t.keys(" ", "  ", pairs) }

func (t Theme) keys(pad, sep string, pairs [][2]string) string {
	chip := lipgloss.NewStyle().Background(t.Raised).Foreground(t.Ink)
	out := make([]string, len(pairs))
	for i, p := range pairs {
		out[i] = chip.Render(pad+p[0]+pad) + t.Dim(" "+p[1])
	}
	return strings.Join(out, sep)
}

// Footer lays out the bottom of a screen w cells wide: key help, and a status after it.
// See FooterSplit.
func (t Theme) Footer(w int, status string, pairs ...[2]string) (above, keys string) {
	return t.FooterSplit(w, status, pairs, nil)
}

// FooterSplit lays out the bottom of a screen w cells wide: the left key help, the right key
// help flush with the right edge, and a status after the left keys. Key help that does not fit
// loses its "move" hint, then its padding, then left hints from the right; the right group is
// kept. A status that does not fit between the groups goes on the row above them (above),
// which is otherwise blank.
func (t Theme) FooterSplit(w int, status string, left, right [][2]string) (above, keys string) {
	l := slices.Clone(left)
	pad, sep := " ", "  "
	width := func() int {
		n := lipgloss.Width(t.keys(pad, sep, l)) + lipgloss.Width(t.keys(pad, sep, right))
		if len(l) > 0 && len(right) > 0 {
			n += 3
		}
		return n
	}
	if width() > w {
		l = slices.DeleteFunc(l, func(p [2]string) bool { return p[1] == "move" })
	}
	if width() > w {
		pad, sep = "", " "
	}
	for width() > w && len(l) > 0 {
		l = l[:len(l)-1]
	}
	lk, rk := t.keys(pad, sep, l), t.keys(pad, sep, right)
	gap := w - lipgloss.Width(lk) - lipgloss.Width(rk)
	if status != "" {
		need := lipgloss.Width(status) + 3
		if len(right) > 0 {
			need += 3
		}
		if gap >= need {
			lk += "   " + status
			gap -= 3 + lipgloss.Width(status)
		} else {
			above = lipgloss.NewStyle().MaxWidth(w).Render(" " + status)
		}
	}
	keys = lk
	if len(right) > 0 {
		keys += strings.Repeat(" ", max(gap, 1)) + rk
	}
	return above, lipgloss.NewStyle().MaxWidth(w).Render(keys)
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

// List renders items as a list rows tall and w cells wide, with the cursor row selected.
// It scrolls so the cursor stays visible.
func (t Theme) List(items []string, cursor, w, rows int) []string {
	start := max(0, min(cursor-rows+1, len(items)-rows))
	var out []string
	for i := start; i < len(items) && len(out) < rows; i++ {
		if i == cursor {
			out = append(out, t.Row(" "+items[i], w))
		} else {
			out = append(out, " "+items[i])
		}
	}
	return out
}

// DetailsWidth is the inner width of Panes' details frame when the panes are w cells wide.
func DetailsWidth(w int) int { return w - max(24, (w-5)/3) - 5 }

// Wrap breaks s, which may be styled, into lines that fit w cells with a one-space indent, so
// a long message is not cut off at a frame's edge. It breaks at spaces and slashes, and
// mid-word only where a word is longer than a line.
func Wrap(s string, w int) []string {
	lines := strings.Split(lipgloss.Wrap(s, max(w-1, 1), " /"), "\n")
	for i, l := range lines {
		lines[i] = " " + strings.TrimLeft(l, " ")
	}
	return lines
}

// Panes draws a list frame and a details frame side by side, w cells wide in all and each
// rows rows tall inside its border. Longer content is cut off.
func (t Theme) Panes(leftTitle string, left []string, cursor int, rightTitle string, right []string, w, rows int) string {
	l := max(24, (w-5)/3)
	r := DetailsWidth(w)
	lines := t.List(left, cursor, l, rows)
	right = right[:min(len(right), rows)]
	for len(lines) < rows {
		lines = append(lines, "")
	}
	for len(right) < rows {
		right = append(right, "")
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, t.Frame(leftTitle, l, nil, lines), " ", t.Frame(rightTitle, r, nil, right))
}
