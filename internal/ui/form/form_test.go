package form

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/siba-dev/warden/internal/theme"
)

func TestFocusSkipsLockedAndVisitsSlots(t *testing.T) {
	m := New(theme.New(true), "Kit", "Name")
	m.AddSlots("Agent")
	m.Lock(0)
	if m.Focus() != 1 {
		t.Fatalf("locking the focused field should move focus on, got %d", m.Focus())
	}
	tab, back := tea.KeyPressMsg{Code: tea.KeyTab}, tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	var order []int
	for range 3 {
		m, _ = m.Update(tab)
		order = append(order, m.Focus())
	}
	if order[0] != 2 || order[1] != 1 || order[2] != 2 {
		t.Errorf("tab order = %v, want [2 1 2] (field 0 is locked)", order)
	}
	m, _ = m.Update(back)
	if m.Focus() != 1 {
		t.Errorf("shift+tab = %d", m.Focus())
	}
	m, _ = m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if m.Value(1) != "x" {
		t.Errorf("typing went elsewhere: %q", m.Value(1))
	}
	for _, l := range m.View(theme.New(true), 40) {
		if lipgloss.Width(l) > 40 {
			t.Errorf("line too wide: %d", lipgloss.Width(l))
		}
	}
}

func TestFit(t *testing.T) {
	got := Fit([]string{"", "a", "", "b", "c", ""}, 3)
	if len(got) != 3 || got[0] != "a" || got[2] != "c" {
		t.Errorf("Fit dropped the wrong lines: %q", got)
	}
	if got := Fit([]string{"a", "b"}, 5); len(got) != 2 {
		t.Errorf("Fit changed lines that fit: %q", got)
	}
}
