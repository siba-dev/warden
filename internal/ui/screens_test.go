package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/sbx"
)

func key(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	}
	if len([]rune(s)) != 1 {
		panic("key: unknown key " + s)
	}
	r := []rune(s)[0]
	return tea.KeyPressMsg{Code: r, Text: s}
}

// press sends keys and runs the commands they return, feeding the results back. Only use it
// where no command waits on a timer (typing, forms, kit checks).
func press(t *testing.T, m Model, keys ...string) Model {
	t.Helper()
	for _, k := range keys {
		n, cmd := m.Update(key(k))
		m = settle(n.(Model), cmd)
	}
	return m
}

func settle(m Model, cmd tea.Cmd) Model {
	if cmd == nil {
		return m
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			m = settle(m, c)
		}
	default:
		n, next := m.Update(msg)
		m = settle(n.(Model), next)
	}
	return m
}

// typeText types s into the focused field.
func typeText(t *testing.T, m Model, s string) Model {
	t.Helper()
	for _, r := range s {
		n, _ := m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		m = n.(Model)
	}
	return m
}

func rendered(m Model) string { return m.View().Content }

func TestAddKitThenProfileThatUsesIt(t *testing.T) {
	kitDir := filepath.Join(t.TempDir(), "py")
	os.Mkdir(kitDir, 0o755)
	store := &config.Store{Dirs: []string{"/a"}}
	m := New(store, sbx.Fake{Kits: map[string]sbx.KitInfo{kitDir: {Kind: "mixin", Name: "py", Version: "1"}}})

	m = press(t, m, "k")
	if !strings.Contains(rendered(m), "No kits yet") {
		t.Fatalf("kits empty state missing:\n%s", rendered(m))
	}
	m = press(t, m, "a")
	m = typeText(t, m, kitDir)
	m = press(t, m, "tab")
	m = typeText(t, m, "Python tools")
	m = press(t, m, "enter")
	if len(store.Kits) != 1 || store.Kits[0].ID != kitDir || store.Kits[0].Name != "Python tools" {
		t.Fatalf("kit not added: %+v\n%s", store.Kits, rendered(m))
	}
	if out := rendered(m); !strings.Contains(out, "✓ verified") {
		t.Errorf("details should show the kit as verified:\n%s", out)
	}

	m = press(t, m, "esc")
	if m.sub != nil {
		t.Fatal("esc should return home")
	}
	m = press(t, m, "p", "a")
	m = typeText(t, m, "Web dev")
	m = press(t, m, "tab", "tab", "right", "tab", "space", "enter") // description, agent → codex, kits, tick
	if len(store.Profiles) != 1 {
		t.Fatalf("profile not added:\n%s", rendered(m))
	}
	p := store.Profiles[0]
	if p.Name != "Web dev" || p.Agent != "codex" || len(p.Kits) != 1 || p.Kits[0] != kitDir {
		t.Errorf("profile = %+v", p)
	}
	if out := rendered(m); !strings.Contains(out, "Python tools") || !strings.Contains(out, "codex") {
		t.Errorf("details missing agent or kit:\n%s", out)
	}

	// The kit is in use, so the kit screen refuses to remove it and names the profile.
	m = press(t, m, "k", "d")
	if out := rendered(m); strings.Contains(out, "Remove kit?") || !strings.Contains(out, "Web dev") {
		t.Errorf("removing a used kit should be refused naming the profile:\n%s", out)
	}
}

func TestRejectedKitStaysInForm(t *testing.T) {
	store := &config.Store{}
	m := press(t, New(store, sbx.Fake{}), "k", "a")
	m = typeText(t, m, "https://example.com/kit")
	m = press(t, m, "tab")
	m = typeText(t, m, "Bad")
	m = press(t, m, "enter")
	if len(store.Kits) != 0 || !strings.Contains(rendered(m), "✕") || !strings.Contains(rendered(m), "Add kit") {
		t.Errorf("an invalid reference should keep the form open with ✕:\n%s", rendered(m))
	}

	agentDir := t.TempDir()
	m = press(t, New(store, sbx.Fake{Kits: map[string]sbx.KitInfo{agentDir: {Kind: "sandbox"}}}), "k", "a")
	m = typeText(t, m, agentDir)
	m = press(t, m, "tab")
	m = typeText(t, m, "Agent kit")
	m = press(t, m, "enter")
	if len(store.Kits) != 0 || !strings.Contains(rendered(m), "agent kit") {
		t.Errorf("an agent kit should be refused:\n%s", rendered(m))
	}
}

func TestRemoteKitIsAddedUnverified(t *testing.T) {
	store := &config.Store{}
	m := press(t, New(store, sbx.Fake{}), "k", "a")
	m = typeText(t, m, "ghcr.io/org/kit:1")
	m = press(t, m, "tab")
	m = typeText(t, m, "Org kit")
	m = press(t, m, "enter")
	if len(store.Kits) != 1 || !strings.Contains(rendered(m), "◐ not verified") {
		t.Errorf("remote kit: %+v\n%s", store.Kits, rendered(m))
	}
}

func TestEditKitKeepsID(t *testing.T) {
	store := &config.Store{Kits: []config.Kit{{ID: "ghcr.io/org/kit:1", Name: "Old"}}}
	m := press(t, New(store, sbx.Fake{}), "k", "e")
	for range 3 {
		m = press(t, m, "backspace")
	}
	m = typeText(t, m, "New")
	m = press(t, m, "enter")
	if k := store.Kits[0]; k.Name != "New" || k.ID != "ghcr.io/org/kit:1" {
		t.Errorf("edit = %+v", k)
	}
}

func TestDeleteDialogs(t *testing.T) {
	store := &config.Store{
		Kits:     []config.Kit{{ID: "ghcr.io/a/a:1", Name: "A"}, {ID: "ghcr.io/b/b:1", Name: "B"}},
		Profiles: []config.Profile{{Name: "P", Agent: "claude"}, {Name: "Q", Agent: "shell"}},
	}
	m := press(t, New(store, sbx.Fake{}), "k", "d")
	if !strings.Contains(rendered(m), "Remove kit?") {
		t.Fatalf("no dialog:\n%s", rendered(m))
	}
	if m = press(t, m, "enter"); len(store.Kits) != 2 {
		t.Error("enter on the default (keep) removed the kit")
	}
	if m = press(t, m, "d", "right", "enter"); len(store.Kits) != 1 || store.Kits[0].Name != "B" {
		t.Errorf("right then enter should remove A: %+v", store.Kits)
	}

	m = press(t, m, "esc", "p", "d", "y")
	if len(store.Profiles) != 1 || store.Profiles[0].Name != "Q" {
		t.Errorf("y should remove profile P: %+v", store.Profiles)
	}
	if m = press(t, m, "d", "n"); len(store.Profiles) != 1 {
		t.Error("n should keep")
	}
}

func TestProfilesEmptyStates(t *testing.T) {
	m := press(t, New(&config.Store{}, sbx.Fake{}), "p")
	if out := rendered(m); !strings.Contains(out, "Add a kit first") {
		t.Errorf("no kits: want the add-a-kit-first prompt:\n%s", out)
	}
	if m = press(t, m, "k"); !strings.Contains(rendered(m), "No kits yet") {
		t.Errorf("k should open the kit catalog:\n%s", rendered(m))
	}
	m = press(t, New(&config.Store{Kits: []config.Kit{{ID: "x/y", Name: "Y"}}}, sbx.Fake{}), "p")
	if out := rendered(m); strings.Contains(out, "Add a kit first") || !strings.Contains(out, "create your first profile") {
		t.Errorf("with kits: want the first-profile prompt:\n%s", out)
	}
}

func TestProfileWithMissingKitShowsWarning(t *testing.T) {
	store := &config.Store{Profiles: []config.Profile{{Name: "P", Agent: "claude", Kits: []string{"/gone"}}}}
	m := press(t, New(store, sbx.Fake{}), "p")
	if out := rendered(m); !strings.Contains(out, "/gone is not in the kit catalog") {
		t.Errorf("details should warn:\n%s", out)
	}
	m = press(t, m, "e")
	if out := rendered(m); !strings.Contains(out, "dropped on save") {
		t.Errorf("form should warn:\n%s", out)
	}
	m = press(t, m, "enter")
	if len(store.Profiles[0].Kits) != 0 {
		t.Errorf("saving should drop the missing kit: %+v", store.Profiles[0])
	}
}

// Kit and profile screens must also keep to the terminal size.
func TestNewScreensFit(t *testing.T) {
	full := &config.Store{
		Dirs: []string{"/a"},
		Kits: []config.Kit{{ID: "/opt/kits/python-with-a-rather-long-directory-name", Name: "Python tools", Description: "uv, ruff and pytest"},
			{ID: "ghcr.io/org/kit:1", Name: "Org"}, {ID: "x/y", Name: "Y"}, {ID: "x/z", Name: "Z"}},
		Profiles: []config.Profile{{Name: "Web dev", Description: "front end", Agent: "claude", Kits: []string{"ghcr.io/org/kit:1", "/gone"}}},
	}
	steps := map[string][]string{
		"kits": {"k"}, "kit add": {"k", "a"}, "kit edit": {"k", "e"}, "kit remove": {"k", "down", "d"},
		"profiles": {"p"}, "profile add": {"p", "a"}, "profile kits": {"p", "a", "tab", "tab", "tab"}, "profile edit": {"p", "e"},
		"profile remove": {"p", "d"},
	}
	for _, hw := range [][2]int{{24, 80}, {40, 120}, {12, 60}} {
		for name, keys := range steps {
			for _, s := range []*config.Store{full, {}} {
				if s != full && (strings.Contains(name, "edit") || strings.Contains(name, "remove")) {
					continue
				}
				m := New(s, sbx.Fake{})
				m.h, m.w = hw[0], hw[1]
				m = press(t, m, keys...)
				if s == full && m.sub == nil {
					t.Fatalf("%s: not on a sub-screen", name)
				}
				lines := strings.Split(rendered(m), "\n")
				if want := max(hw[0], 12); len(lines) != want {
					t.Errorf("%s %v (empty=%v): %d lines, want %d\n%s", name, hw, s != full, len(lines), want, rendered(m))
				}
				for i, l := range lines {
					if lipgloss.Width(l) > max(hw[1], 60) {
						t.Errorf("%s %v line %d too wide: %d", name, hw, i, lipgloss.Width(l))
					}
				}
			}
		}
	}
}
