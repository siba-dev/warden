// Package form is a small group of labelled text fields with tab/shift+tab focus, themed by
// internal/theme. A screen can add focus slots of its own after the text fields (AddSlots):
// the form cycles focus through them but leaves their keys and drawing to the screen.
package form

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/siba-dev/warden/internal/theme"
)

type Model struct {
	labels []string
	inputs []textinput.Model
	locked []bool   // shown, but not editable and skipped by tab
	slots  []string // labels of the screen's own focus slots after the text fields
	focus  int
}

// New makes a form with one text field per label; the first editable field has focus.
func New(t theme.Theme, labels ...string) Model {
	m := Model{labels: labels, locked: make([]bool, len(labels))}
	for range labels {
		in := textinput.New()
		in.Prompt = ""
		in.CharLimit = 512
		in.SetStyles(styles(t))
		m.inputs = append(m.inputs, in)
	}
	m.setFocus(0)
	return m
}

func styles(t theme.Theme) textinput.Styles {
	s := textinput.Styles{Cursor: textinput.CursorStyle{Color: t.Accent, Shape: tea.CursorBlock}}
	s.Focused.Text = lipgloss.NewStyle().Foreground(t.Ink)
	s.Focused.Placeholder = lipgloss.NewStyle().Foreground(t.Muted)
	s.Blurred.Text = lipgloss.NewStyle().Foreground(t.Ink)
	s.Blurred.Placeholder = lipgloss.NewStyle().Foreground(t.Muted)
	return s
}

// AddSlots adds focus slots after the text fields for the screen to handle, such as a picker.
// Their labels share the form's label column (see Line).
func (m *Model) AddSlots(labels ...string) { m.slots = append(m.slots, labels...) }

// SetTheme restyles the fields, for when the terminal background becomes known.
func (m *Model) SetTheme(t theme.Theme) {
	for i := range m.inputs {
		m.inputs[i].SetStyles(styles(t))
	}
}

func (m *Model) SetValue(i int, v string)       { m.inputs[i].SetValue(v) }
func (m Model) Value(i int) string              { return strings.TrimSpace(m.inputs[i].Value()) }
func (m *Model) SetPlaceholder(i int, p string) { m.inputs[i].Placeholder = p }

// Lock makes field i read-only; it is still shown. The focus moves off it.
func (m *Model) Lock(i int) {
	m.locked[i] = true
	if m.focus == i {
		m.setFocus(m.focus)
	}
}

// Focus is the focused slot: a field index, or len(fields)+n for the screen's extra slot n.
func (m Model) Focus() int { return m.focus }

// Fields is the number of text fields.
func (m Model) Fields() int { return len(m.inputs) }

// setFocus focuses slot i, or the next one that is not locked.
func (m *Model) setFocus(i int) { m.move(i, 1) }

func (m *Model) move(i, step int) {
	n := len(m.inputs) + len(m.slots)
	for range n {
		i = (i%n + n) % n
		if i >= len(m.inputs) || !m.locked[i] {
			break
		}
		i += step
	}
	m.focus = i
	for j := range m.inputs {
		if j == i {
			m.inputs[j].Focus()
		} else {
			m.inputs[j].Blur()
		}
	}
}

// Update handles tab and shift+tab and passes other input to the focused text field.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "tab", "down":
			m.move(m.focus+1, 1)
			return m, nil
		case "shift+tab", "up":
			m.move(m.focus-1, -1)
			return m, nil
		}
	}
	if m.focus >= len(m.inputs) {
		return m, nil
	}
	var cmd tea.Cmd
	m.inputs[m.focus], cmd = m.inputs[m.focus].Update(msg)
	return m, cmd
}

// LabelWidth is the column the field values start at.
func (m Model) LabelWidth() int {
	w := 0
	for _, l := range append(slices.Clone(m.labels), m.slots...) {
		w = max(w, lipgloss.Width(l))
	}
	return w + 4 // marker, space, label, two spaces
}

// Line renders a form row in the form's layout: a focus marker, the label and the value, w cells wide.
func (m Model) Line(t theme.Theme, label string, focused bool, value string) string {
	mark := "  "
	if focused {
		mark = t.Accented("▸ ")
	}
	lbl := label + strings.Repeat(" ", max(m.LabelWidth()-2-lipgloss.Width(label), 0))
	if focused {
		lbl = t.Accented(lbl)
	} else {
		lbl = t.Dim(lbl)
	}
	return mark + lbl + value
}

// View renders the text fields, w cells wide. The focused field is one line that scrolls as
// you type; any other field whose value is too long wraps onto more lines, so it can be read.
func (m Model) View(t theme.Theme, w int) []string {
	vw := max(w-m.LabelWidth()-1, 4)
	var out []string
	for i, in := range m.inputs {
		focused := i == m.focus
		if focused && !m.locked[i] {
			in.SetWidth(vw)
			out = append(out, m.Line(t, m.labels[i], true, in.View()))
			continue
		}
		style := t.Ink
		if m.locked[i] {
			style = t.Muted
		}
		v := lipgloss.NewStyle().Foreground(style)
		if in.Value() == "" {
			in.SetWidth(vw)
			out = append(out, m.Line(t, m.labels[i], focused, in.View())) // the placeholder
			continue
		}
		for j, l := range strings.Split(lipgloss.Wrap(in.Value(), vw, " /,"), "\n") {
			if j == 0 {
				out = append(out, m.Line(t, m.labels[i], focused, v.Render(l)))
			} else {
				out = append(out, strings.Repeat(" ", m.LabelWidth())+v.Render(strings.TrimLeft(l, " ")))
			}
		}
	}
	return out
}

// Fit makes lines at most n long: blank lines go first, then lines from the end.
func Fit(lines []string, n int) []string {
	for i := len(lines) - 1; len(lines) > n && i >= 0; i-- {
		if strings.TrimSpace(lines[i]) == "" {
			lines = append(lines[:i:i], lines[i+1:]...)
		}
	}
	return lines[:min(len(lines), max(n, 0))]
}
