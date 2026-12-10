package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/siba-dev/warden/internal/projects"
	"github.com/siba-dev/warden/internal/sbx"
)

// TestFillsHeight checks every screen is exactly as tall as the terminal and never wider.
func TestFillsHeight(t *testing.T) {
	s := &projects.Store{Dirs: []string{"/home/siba/a", "/home/siba/b"}}
	for _, hw := range [][2]int{{24, 80}, {40, 120}, {12, 60}} {
		m := New(s, sbx.Fake{})
		m.h, m.w = hw[0], hw[1]
		scr := map[string]Model{"home": m, "empty": func() Model { e := New(&projects.Store{}, sbx.Fake{}); e.h, e.w = hw[0], hw[1]; return e }()}
		c := m
		c.confirm = true
		scr["confirm"] = c
		pk, _ := m.key(tea.KeyPressMsg{Code: 'a'})
		scr["picker"] = pk.(Model)
		for name, mm := range scr {
			out := mm.View().Content
			lines := strings.Split(out, "\n")
			want := max(hw[0], 12)
			if len(lines) != want {
				t.Errorf("%s %v: %d lines, want %d", name, hw, len(lines), want)
			}
			for i, l := range lines {
				if lipgloss.Width(l) > max(hw[1], 60) {
					t.Errorf("%s %v line %d too wide", name, hw, i)
				}
			}
		}
	}
}
