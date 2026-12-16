package theme

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestFrameLinesAreEqualWidth(t *testing.T) {
	th := New(true)
	long := strings.Repeat("x", 200)
	f := th.Frame("Title", 30, []string{"head"}, []string{"", "short", long, th.Row(" sel", 30), "● wide glyph"})
	for i, l := range strings.Split(f, "\n") {
		if w := lipgloss.Width(l); w != 32 {
			t.Errorf("line %d width %d, want 32: %q", i, w, l)
		}
	}
}

func TestFooterFitsWidth(t *testing.T) {
	th := New(true)
	pairs := [][2]string{{"↑↓", "move"}, {"a", "add"}, {"d", "remove"}, {"r", "refresh"}, {"p", "profiles"}, {"k", "kits"}, {"q", "quit"}}
	for _, w := range []int{60, 80, 120} {
		above, keys := th.Footer(w, th.Err("✕ kit is used by profiles Web dev, Data: remove it there first"), pairs...)
		if lipgloss.Width(keys) > w || lipgloss.Width(above) > w {
			t.Errorf("w=%d: too wide: %d / %d", w, lipgloss.Width(keys), lipgloss.Width(above))
		}
		if plain := ansi.Strip(keys); !strings.Contains(plain, "quit") {
			t.Errorf("w=%d: last key dropped: %q", w, plain)
		}
		if plain := ansi.Strip(above + keys); !strings.Contains(plain, "used by") {
			t.Errorf("w=%d: status lost", w)
		}
	}
	if above, keys := th.Footer(120, "ok", [2]string{"q", "quit"}); above != "" || !strings.HasSuffix(ansi.Strip(keys), "   ok") {
		t.Errorf("a short status goes beside the keys: %q %q", above, keys)
	}
}

func TestWrapKeepsLongMessagesInsideTheFrame(t *testing.T) {
	th := New(true)
	msg := th.Err("✕ kit /var/home/siba/IdeaProjects/siba-dev/warden/example-kit is a v3 source kit and this load path has no kit builder configured")
	lines := Wrap(msg, 40)
	if len(lines) < 3 {
		t.Fatalf("not wrapped: %q", lines)
	}
	var all string
	for _, l := range lines {
		if w := lipgloss.Width(l); w > 40 {
			t.Errorf("line %q is %d wide", l, w)
		}
		all += strings.TrimSpace(ansi.Strip(l)) + " "
	}
	for _, want := range []string{"example-kit", "no kit builder configured"} {
		if !strings.Contains(all, want) {
			t.Errorf("lost %q: %q", want, all)
		}
	}
	if got := Wrap("short", 40); len(got) != 1 || got[0] != " short" {
		t.Errorf("short = %q", got)
	}
}

func TestFooterSplitKeepsTheRightGroupFlush(t *testing.T) {
	th := New(true)
	left := [][2]string{{"↑↓", "move"}, {"a", "add"}, {"d", "remove"}, {"s", "profile"}, {"enter", "run"}, {"u", "update"}, {"x", "delete"}}
	right := [][2]string{{"p", "profiles"}, {"k", "kits"}, {"q", "quit"}}
	for _, w := range []int{140, 100, 80, 60, 40} {
		above, keys := th.FooterSplit(w, "", left, right)
		plain := ansi.Strip(keys)
		words := strings.Join(strings.Fields(plain), " ")
		if above != "" || ansi.StringWidth(plain) != w || !strings.HasSuffix(words, "q quit") || !strings.Contains(words, "p profiles") {
			t.Errorf("%d wide: %q", w, plain)
		}
		if w >= 100 && !strings.Contains(words, "x delete") {
			t.Errorf("%d wide drops left keys: %q", w, plain)
		}
	}
	// A status sits after the left keys when it fits, else above.
	if above, keys := th.FooterSplit(140, "✓ ok", left[:2], right); above != "" || !strings.Contains(ansi.Strip(keys), "a  add   ✓ ok") {
		t.Errorf("status beside: %q / %q", above, ansi.Strip(keys))
	}
	if above, _ := th.FooterSplit(80, strings.Repeat("x", 50), left, right); !strings.Contains(above, "xxx") {
		t.Errorf("status above: %q", above)
	}
}
