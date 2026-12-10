package dirpicker

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestNavigate(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "b", "inner"), 0o755)
	os.MkdirAll(filepath.Join(root, "a"), 0o755)
	os.MkdirAll(filepath.Join(root, ".hidden"), 0o755)
	os.WriteFile(filepath.Join(root, "file"), nil, 0o644)

	m := New(root)
	if got := m.entries; len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("entries = %v, want [a b] (no files, no hidden)", got)
	}
	m, _ = m.Update(tea.KeyPressMsg{Code: 'j'})          // cursor on b
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // open b
	if m.dir != filepath.Join(root, "b") {
		t.Fatalf("dir = %s", m.dir)
	}
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyLeft}) // back up
	if m.dir != root || m.entries[m.cursor] != "b" {
		t.Fatalf("dir=%s cursor on %q", m.dir, m.entries[m.cursor])
	}
}
