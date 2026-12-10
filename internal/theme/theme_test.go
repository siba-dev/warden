package theme

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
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
