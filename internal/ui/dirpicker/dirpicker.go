// Package dirpicker is a small cross-platform directory chooser.
package dirpicker

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// ChosenMsg is sent when the user picks a directory; CancelMsg when they back out.
type ChosenMsg struct{ Path string }
type CancelMsg struct{}

type Model struct {
	dir        string
	entries    []string // sub-directory names
	cursor     int
	showHidden bool
	err        error
	height     int
}

// New starts the chooser in start, falling back to the home dir.
func New(start string) Model {
	if start == "" {
		start, _ = os.UserHomeDir()
	}
	m := Model{height: 15}
	m.cd(start)
	return m
}

func (m *Model) SetHeight(h int) { m.height = max(h, 3) }

func (m *Model) cd(dir string) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		m.err = err
		return
	}
	m.err, m.dir, m.cursor, m.entries = nil, dir, 0, m.entries[:0]
	for _, e := range ents {
		if !e.IsDir() && !isDirLink(filepath.Join(dir, e.Name())) {
			continue
		}
		if !m.showHidden && strings.HasPrefix(e.Name(), ".") {
			continue
		}
		m.entries = append(m.entries, e.Name())
	}
	sort.Slice(m.entries, func(i, j int) bool {
		return strings.ToLower(m.entries[i]) < strings.ToLower(m.entries[j])
	})
}

func isDirLink(p string) bool { fi, err := os.Stat(p); return err == nil && fi.IsDir() }

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch k.String() {
	case "up", "k":
		m.cursor = max(m.cursor-1, 0)
	case "down", "j":
		m.cursor = min(m.cursor+1, len(m.entries)-1)
	case "right", "l", "enter":
		if len(m.entries) > 0 {
			m.cd(filepath.Join(m.dir, m.entries[m.cursor]))
		}
	case "left", "h", "backspace":
		prev := filepath.Base(m.dir)
		m.cd(filepath.Dir(m.dir))
		for i, e := range m.entries { // keep the cursor on the dir we came from
			if e == prev {
				m.cursor = i
			}
		}
	case ".":
		m.showHidden = !m.showHidden
		m.cd(m.dir)
	case "space", "s":
		return m, func() tea.Msg { return ChosenMsg{m.dir} }
	case "esc":
		return m, func() tea.Msg { return CancelMsg{} }
	}
	return m, nil
}
