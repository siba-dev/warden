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
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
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

// addKit fills the add-kit form on the kits screen: name and type first, so that the fetch
// when focus leaves the reference does not change them, then the reference, then enter.
// (The type selector starts on mixin; workload is one step right.)
func addKit(t *testing.T, m Model, ref, name string, workload bool) Model {
	t.Helper()
	m = press(t, m, "a", "down")
	m = typeText(t, m, name)
	m = press(t, m, "down", "down", "right")
	if !workload {
		m = press(t, m, "right")
	}
	m = press(t, m, "up", "up", "up")
	m = typeText(t, m, ref)
	return press(t, m, "enter")
}

func TestAddKitsThenProfileThatUsesThem(t *testing.T) {
	kitDir := filepath.Join(t.TempDir(), "py")
	os.Mkdir(kitDir, 0o755)
	store := &config.Store{Dirs: []string{"/a"}}
	m := New(store, sbx.Fake{Kits: map[string]sbx.KitInfo{
		kitDir: {Kind: "mixin", Name: "py", Version: "1"}, "sbx/claude": {Kind: "sandbox", Name: "claude"}}})

	m = press(t, m, "k")
	if !strings.Contains(rendered(m), "No kits yet") {
		t.Fatalf("kits empty state missing:\n%s", rendered(m))
	}
	m = addKit(t, m, "sbx/claude", "Claude", true)
	if len(store.Kits) != 1 || store.Kits[0].Kind != config.KindWorkload || store.Kits[0].ID != "sbx/claude" {
		t.Fatalf("workload not added: %+v\n%s", store.Kits, rendered(m))
	}
	if out := rendered(m); !strings.Contains(out, "✓ verified") || !strings.Contains(out, "OCI workload") || !strings.Contains(out, "Claude · workload") {
		t.Errorf("a registry workload is verified through sbx:\n%s", out)
	}
	m = addKit(t, m, kitDir, "Python tools", false)
	if len(store.Kits) != 2 || store.Kits[1].ID != kitDir || store.Kits[1].Kind != config.KindMixin {
		t.Fatalf("mixin not added: %+v\n%s", store.Kits, rendered(m))
	}
	if out := rendered(m); !strings.Contains(out, "✓ verified") {
		t.Errorf("details should show the local mixin as verified:\n%s", out)
	}

	m = press(t, m, "esc")
	if m.sub != nil {
		t.Fatal("esc should return home")
	}
	m = press(t, m, "p", "a")
	m = typeText(t, m, "Web dev")
	m = press(t, m, "tab", "tab", "tab", "space", "enter") // description, workload (Claude), mixins, tick
	if len(store.Profiles) != 1 {
		t.Fatalf("profile not added:\n%s", rendered(m))
	}
	p := store.Profiles[0]
	if p.Name != "Web dev" || p.Workload != "sbx/claude" || len(p.Mixins) != 1 || p.Mixins[0] != kitDir {
		t.Errorf("profile = %+v", p)
	}
	if out := rendered(m); !strings.Contains(out, "Python tools") || !strings.Contains(out, "Claude") {
		t.Errorf("details missing workload or mixin:\n%s", out)
	}

	// Both kits are in use, so the kit screen refuses to remove them and names the profile.
	m = press(t, m, "k", "d")
	if out := rendered(m); strings.Contains(out, "Remove kit?") || !strings.Contains(out, "Web dev (workload)") {
		t.Errorf("removing the used workload should be refused naming the profile:\n%s", out)
	}
}

func TestRejectedKitStaysInForm(t *testing.T) {
	store := &config.Store{}
	m := addKit(t, press(t, New(store, sbx.Fake{}), "k"), "https://example.com/kit", "Bad", false)
	if len(store.Kits) != 0 || !strings.Contains(rendered(m), "✕") || !strings.Contains(rendered(m), "Add kit") {
		t.Errorf("an invalid reference should keep the form open with ✕:\n%s", rendered(m))
	}

	agentDir, mixinDir := t.TempDir(), t.TempDir()
	c := sbx.Fake{Kits: map[string]sbx.KitInfo{agentDir: {Kind: "sandbox"}, mixinDir: {Kind: "mixin"}}}
	m = addKit(t, press(t, New(store, c), "k"), agentDir, "Agent kit", false)
	if len(store.Kits) != 0 || !strings.Contains(rendered(m), "this is a workload kit, not a mixin") {
		t.Errorf("a workload kit chosen as mixin should be refused:\n%s", rendered(m))
	}
	m = addKit(t, press(t, New(store, c), "k"), mixinDir, "Mixin", true)
	if len(store.Kits) != 0 || !strings.Contains(rendered(m), "this is a mixin kit, not a workload") {
		t.Errorf("a mixin chosen as workload should be refused:\n%s", rendered(m))
	}
	m = addKit(t, press(t, New(store, c), "k"), agentDir, "Agent kit", true)
	if len(store.Kits) != 1 || store.Kits[0].Kind != config.KindWorkload || !strings.Contains(rendered(m), "✓ verified") {
		t.Errorf("a workload kit chosen as workload should be added: %+v\n%s", store.Kits, rendered(m))
	}
}

func TestEditKitKeepsIDAndKind(t *testing.T) {
	store := &config.Store{Kits: []config.Kit{{ID: "ghcr.io/org/kit:1", Kind: config.KindWorkload, Name: "Old"}}}
	m := press(t, New(store, sbx.Fake{}), "k", "e")
	for range 3 {
		m = press(t, m, "backspace")
	}
	m = typeText(t, m, "New")
	m = press(t, m, "tab", "tab", "right", "enter") // there is no type selector to move
	if k := store.Kits[0]; k.Name != "New" || k.ID != "ghcr.io/org/kit:1" || k.Kind != config.KindWorkload {
		t.Errorf("edit = %+v", k)
	}
}

func TestFetchKitFillsForm(t *testing.T) {
	store := &config.Store{}
	c := sbx.Fake{Kits: map[string]sbx.KitInfo{
		"sbx/claude":    {Kind: "sandbox", Name: "claude", DisplayName: "Claude Code", Description: "The Claude agent"},
		"org/py:1":      {Kind: "mixin", Name: "py", Description: "Python tools"},
		"org/nothing:1": {},
		"org/agent:1":   {Kind: "workload", Name: "agent"},
		"org/tools:1":   {Kind: "mixin", Name: "tools"},
	}}
	// Leaving the reference fetches; the type follows the kit.
	m := press(t, New(store, c), "k", "a")
	m = typeText(t, m, "sbx/claude")
	m = press(t, m, "tab")
	out := rendered(m)
	if !strings.Contains(out, "Claude Code") || !strings.Contains(out, "The Claude agent") ||
		!strings.Contains(out, "✓ fetched name, description, type from the kit") {
		t.Fatalf("leaving the reference should fill the form from the kit:\n%s", out)
	}
	m = press(t, m, "enter")
	if len(store.Kits) != 1 {
		t.Fatalf("kit not added:\n%s", rendered(m))
	}
	if k := store.Kits[0]; k.Name != "Claude Code" || k.Description != "The Claude agent" || k.Kind != config.KindWorkload {
		t.Errorf("kit = %+v", k)
	}

	// A typed name stays; only the empty description is filled.
	m = press(t, m, "a", "down")
	m = typeText(t, m, "Typed")
	m = press(t, m, "up")
	m = typeText(t, m, "org/py:1")
	m = press(t, m, "tab", "enter")
	if len(store.Kits) != 2 || store.Kits[1].Name != "Typed" || store.Kits[1].Description != "Python tools" {
		t.Fatalf("kits = %+v\n%s", store.Kits, rendered(m))
	}

	// A type the user chose before the fetch stays, so the check refuses the workload as a mixin.
	m = press(t, m, "a", "down", "down", "down", "right", "right", "up", "up", "up")
	m = typeText(t, m, "org/agent:1")
	m = press(t, m, "tab")
	if out := rendered(m); !strings.Contains(out, "✓ fetched name from the kit") {
		t.Errorf("a chosen type should not be fetched:\n%s", out)
	}
	if m = press(t, m, "enter"); !strings.Contains(rendered(m), "this is a workload kit, not a mixin") {
		t.Errorf("the chosen type should be checked:\n%s", rendered(m))
	}
	// Choosing the type after the fetch sticks too; tabbing past the same reference does not fetch again.
	m = press(t, m, "esc", "a")
	m = typeText(t, m, "org/tools:1")
	m = press(t, m, "down", "down", "down", "right", "up", "up", "up", "tab", "enter")
	if !strings.Contains(rendered(m), "this is a mixin kit, not a workload") {
		t.Errorf("a type chosen after the fetch should stay:\n%s", rendered(m))
	}

	m = press(t, m, "esc", "a")
	m = typeText(t, m, "org/nothing:1")
	if m = press(t, m, "tab"); strings.Contains(rendered(m), "✓ fetched") || strings.Contains(rendered(m), "✕") {
		t.Errorf("an empty spec should leave the form quiet:\n%s", rendered(m))
	}
	m = press(t, m, "esc", "a")
	m = typeText(t, m, "org/missing:1")
	if m = press(t, m, "tab"); !strings.Contains(rendered(m), "✕") || !strings.Contains(rendered(m), "Add kit") {
		t.Errorf("a kit that does not load should show ✕ in the form:\n%s", rendered(m))
	}
}

func TestFetchKitFromList(t *testing.T) {
	store := &config.Store{Kits: []config.Kit{{ID: "sbx/claude", Kind: config.KindMixin, Name: "Old", Description: "old"}}}
	c := sbx.Fake{Kits: map[string]sbx.KitInfo{"sbx/claude": {Kind: "sandbox", Name: "claude", Description: "agent"}}}
	m := press(t, New(store, c), "k")
	if !strings.Contains(rendered(m), "fetch info") {
		t.Errorf("the key help should offer f:\n%s", rendered(m))
	}
	m = press(t, m, "f")
	if out := rendered(m); !strings.Contains(out, "Edit kit") || !strings.Contains(out, "the kit is now a workload") {
		t.Errorf("f should open the edit form and point out the changed type:\n%s", out)
	}
	m = press(t, m, "enter")
	if k := store.Kits[0]; k.Name != "claude" || k.Description != "agent" || k.Kind != config.KindMixin {
		t.Errorf("f should replace name and description but keep the type: %+v", k)
	}
}

func TestDeleteDialogs(t *testing.T) {
	store := &config.Store{
		Kits: []config.Kit{{ID: "ghcr.io/a/a:1", Kind: config.KindMixin, Name: "A"}, {ID: "ghcr.io/b/b:1", Kind: config.KindMixin, Name: "B"},
			{ID: "sbx/claude", Kind: config.KindWorkload, Name: "Claude"}},
		Profiles: []config.Profile{{Name: "P", Workload: "sbx/claude"}, {Name: "Q", Workload: "sbx/claude"}},
	}
	m := press(t, New(store, sbx.Fake{}), "k", "d")
	if !strings.Contains(rendered(m), "Remove kit?") {
		t.Fatalf("no dialog:\n%s", rendered(m))
	}
	if m = press(t, m, "enter"); len(store.Kits) != 3 {
		t.Error("enter on the default (keep) removed the kit")
	}
	if m = press(t, m, "d", "right", "enter"); len(store.Kits) != 2 || store.Kits[0].Name != "B" {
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
	for name, s := range map[string]*config.Store{
		"no kits":     {},
		"mixins only": {Kits: []config.Kit{{ID: "x/y", Kind: config.KindMixin, Name: "Y"}}},
	} {
		m := press(t, New(s, sbx.Fake{}), "p")
		if out := rendered(m); !strings.Contains(out, "Add a workload kit first") {
			t.Errorf("%s: want the add-a-workload-first prompt:\n%s", name, out)
		}
		if m = press(t, m, "a"); m.sub == nil || strings.Contains(rendered(m), "Add profile") {
			t.Errorf("%s: a must not open the form without a workload kit:\n%s", name, rendered(m))
		}
	}
	m := press(t, New(&config.Store{}, sbx.Fake{}), "p", "k")
	if !strings.Contains(rendered(m), "No kits yet") {
		t.Errorf("k should open the kit catalog:\n%s", rendered(m))
	}
	m = press(t, New(&config.Store{Kits: []config.Kit{{ID: "sbx/claude", Kind: config.KindWorkload, Name: "Claude"}}}, sbx.Fake{}), "p")
	if out := rendered(m); strings.Contains(out, "workload kit first") || !strings.Contains(out, "create your first profile") {
		t.Errorf("with a workload: want the first-profile prompt:\n%s", out)
	}
	if m = press(t, m, "a"); !strings.Contains(rendered(m), "No mixins in the catalog") {
		t.Errorf("the form should say there are no mixins:\n%s", rendered(m))
	}
}

func TestProfileWithMissingKitsShowsWarning(t *testing.T) {
	store := &config.Store{
		Kits:     []config.Kit{{ID: "sbx/codex", Kind: config.KindWorkload, Name: "Codex"}},
		Profiles: []config.Profile{{Name: "P", Workload: "sbx/gone", Mixins: []string{"/gone"}}},
	}
	m := press(t, New(store, sbx.Fake{}), "p")
	if out := rendered(m); !strings.Contains(out, "sbx/gone is not in the kit catalog") || !strings.Contains(out, "/gone is not in the kit catalog") {
		t.Errorf("details should warn:\n%s", out)
	}
	m = press(t, m, "e")
	if out := rendered(m); !strings.Contains(out, "replaced or dropped on save") {
		t.Errorf("form should warn:\n%s", out)
	}
	m = press(t, m, "enter")
	if p := store.Profiles[0]; p.Workload != "sbx/codex" || len(p.Mixins) != 0 {
		t.Errorf("saving should take the chosen workload and drop the missing mixin: %+v", p)
	}
}

// Kit and profile screens must also keep to the terminal size.
func TestNewScreensFit(t *testing.T) {
	full := &config.Store{
		Dirs: []string{"/a"},
		Kits: []config.Kit{{ID: "/opt/kits/python-with-a-rather-long-directory-name", Kind: config.KindMixin, Name: "Python tools", Description: "uv, ruff and pytest"},
			{ID: "ghcr.io/org/kit:1", Kind: config.KindMixin, Name: "Org"}, {ID: "sbx/claude", Kind: config.KindWorkload, Name: "Claude"},
			{ID: "x/y", Kind: config.KindMixin, Name: "Y"}, {ID: "x/z", Kind: config.KindMixin, Name: "Z"}, {ID: "x/broken", Name: "No kind"}},
		Profiles: []config.Profile{{Name: "Web dev", Description: "front end", Workload: "sbx/claude", Mixins: []string{"ghcr.io/org/kit:1", "/gone"}}},
	}
	steps := map[string][]string{
		"kits": {"k"}, "kit add": {"k", "a"}, "kit add type": {"k", "a", "tab", "tab", "tab"}, "kit edit": {"k", "e"},
		"kit remove": {"k", "down", "d"}, "kit without kind": {"k", "down", "down", "down", "down", "down"},
		"profiles": {"p"}, "profile add": {"p", "a"}, "profile workload": {"p", "a", "tab", "tab"},
		"profile mixins": {"p", "a", "tab", "tab", "tab"}, "profile edit": {"p", "e"}, "profile remove": {"p", "d"},
	}
	for _, hw := range [][2]int{{24, 80}, {40, 120}, {12, 60}} {
		for name, keys := range steps {
			for _, s := range []*config.Store{full, {}} {
				if s != full && (strings.Contains(name, "edit") || strings.Contains(name, "remove") || strings.Contains(name, "kind")) {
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

func TestKitsAndProfilesLinkBothWays(t *testing.T) {
	store := &config.Store{}
	m := press(t, New(store, sbx.Fake{Kits: map[string]sbx.KitInfo{"sbx/p": {Kind: "mixin"}}}), "k", "p")
	if out := rendered(m); !strings.Contains(out, "No profiles yet") {
		t.Fatalf("p on the kits screen should open profiles:\n%s", out)
	}
	if m = press(t, m, "k"); !strings.Contains(rendered(m), "No kits yet") {
		t.Fatalf("k on the profiles screen should open kits:\n%s", rendered(m))
	}
	m = press(t, m, "a")
	m = typeText(t, m, "sbx/p")
	m = press(t, m, "tab")
	m = typeText(t, m, "p")
	if out := rendered(m); !strings.Contains(out, "Add kit") || !strings.Contains(out, "sbx/p") {
		t.Errorf("p in the form should be typed, not switch screens:\n%s", out)
	}
	if m = press(t, m, "enter"); len(store.Kits) != 1 || store.Kits[0].Name != "p" {
		t.Errorf("kit = %+v", store.Kits)
	}
}

func TestLongDescriptionWraps(t *testing.T) {
	desc := "A very long description of this kit that goes on and on, with uv, ruff, pytest, mypy and " +
		"a lot of other tooling that people want to use in their sandbox every day"
	store := &config.Store{
		Kits:     []config.Kit{{ID: "sbx/claude", Kind: config.KindWorkload, Name: "Claude", Description: desc}},
		Profiles: []config.Profile{{Name: "P", Description: desc, Workload: "sbx/claude"}},
	}
	n, _ := New(store, sbx.Fake{}).Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m := n.(Model)
	ends := func(out string) bool { return strings.Contains(out, "sandbox every day") }

	m = press(t, m, "k")
	if !ends(rendered(m)) {
		t.Errorf("the kit details should wrap the description:\n%s", rendered(m))
	}
	if m = press(t, m, "e"); !ends(rendered(m)) { // focus is on the name; the description wraps
		t.Errorf("the edit form should wrap an unfocused description:\n%s", rendered(m))
	}
	m = press(t, m, "tab") // the description has the focus
	if m = typeText(t, m, " more"); !strings.Contains(rendered(m), "every day more") {
		t.Errorf("the description should wrap while it is edited:\n%s", rendered(m))
	}
	if m = press(t, m, "esc", "p"); !ends(rendered(m)) {
		t.Errorf("the profile details should wrap the description:\n%s", rendered(m))
	}
}
