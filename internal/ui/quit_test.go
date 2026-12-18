package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/siba-dev/warden/internal/sbx"
)

// lastLine is the key help row, with runs of spaces collapsed.
func lastLine(m Model) string {
	lines := strings.Split(plain(m), "\n")
	return strings.Join(strings.Fields(lines[len(lines)-1]), " ")
}

func TestQuitIsOfferedOnEveryScreen(t *testing.T) {
	store := createStore()
	store.Assigned = map[string]string{appDir: "Web dev"}
	home := loaded(New(store, sbx.Fake{KitImages: okKits()}))
	home.w = 120
	for name, c := range map[string]struct {
		keys  []string
		right string // the end of the key help
	}{
		"home":            {nil, "p profiles k kits q quit"},
		"first run":       {nil, "p profiles k kits q quit"},
		"kits":            {[]string{"k"}, "p profiles q quit"},
		"profiles":        {[]string{"p"}, "k kits q quit"},
		"kit form":        {[]string{"k", "a"}, "ctrl+c quit"},
		"profile form":    {[]string{"p", "a"}, "ctrl+c quit"},
		"remove kit":      {[]string{"k", "d"}, "q quit"},
		"profile chooser": {[]string{"s"}, "q quit"},
		"remove project":  {[]string{"d"}, "q quit"},
		"directory":       {[]string{"a"}, "q quit"},
		"delete sandbox":  {nil, "q quit"},
	} {
		m := home
		if name == "first run" {
			m = loaded(New(createStore(), sbx.Fake{}))
			m.store.Dirs = nil
		}
		m = press(t, m, c.keys...)
		if got := lastLine(m); !strings.HasSuffix(got, c.right) {
			t.Errorf("%s: key help %q should end in %q", name, got, c.right)
		}
	}
}

func TestQKeyQuitsUnlessTyping(t *testing.T) {
	m := loaded(New(createStore(), sbx.Fake{KitImages: okKits()}))
	for _, keys := range [][]string{nil, {"k"}, {"p"}, {"s"}, {"d"}, {"a"}} {
		n := press(t, m, keys...)
		if _, cmd := n.Update(key("q")); cmd == nil {
			t.Errorf("%v then q: no command", keys)
		} else if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%v then q did not quit", keys)
		}
	}
	form := press(t, m, "k", "a")
	n, cmd := form.Update(key("q"))
	if cmd != nil {
		if _, ok := cmd().(tea.QuitMsg); ok {
			t.Fatal("q in a text field must be typed, not quit")
		}
	}
	if !strings.Contains(plain(n.(Model)), "q") {
		t.Error("q was not typed")
	}
}
