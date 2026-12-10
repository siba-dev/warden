// Package ui is warden's root Bubble Tea model.
package ui

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/siba-dev/warden/internal/projects"
	"github.com/siba-dev/warden/internal/sbx"
	"github.com/siba-dev/warden/internal/theme"
	"github.com/siba-dev/warden/internal/ui/dirpicker"
)

// quitWindow is how long the second ctrl+c is accepted.
const quitWindow = 2 * time.Second

// pollEvery is how often the sandbox list refreshes.
const pollEvery = 5 * time.Second

// sandboxesMsg carries the result of one `sbx ls`, already matched to the project directories.
type sandboxesMsg struct {
	matches map[string][]sbx.Sandbox
	err     error
}

type pollMsg struct{}

func poll() tea.Cmd { return tea.Tick(pollEvery, func(time.Time) tea.Msg { return pollMsg{} }) }

func (m *Model) removeSelected() {
	_ = m.store.Remove(m.store.Dirs[m.cursor])
	m.cursor = max(min(m.cursor, len(m.store.Dirs)-1), 0)
	m.confirm = false
}

// Rows around the body: title chip, blank, blank, key help.
const chrome = 4

// Rows a chooser frame uses besides its entries: chrome, plus top, path, divider and bottom borders.
const pickerChrome = chrome + 4

type disarmMsg int

type Model struct {
	store         *projects.Store
	th            theme.Theme
	cursor        int
	picker        *dirpicker.Model // non-nil while choosing a directory
	confirm       bool             // asking whether to remove the selected project
	confirmRemove bool             // which choice has focus in that dialog; false (keep) is the default
	status        string
	sbx           sbx.Client
	matches       map[string][]sbx.Sandbox // sandboxes per project directory
	sbxErr        error                    // why the last `sbx ls` failed, if it did
	loaded        bool                     // a first `sbx ls` has finished
	fetching      bool                     // an `sbx ls` is in flight
	quitArm       int                      // non-zero while a second ctrl+c will quit; identifies the timer that disarms it
	quitSeq       int
	w, h          int
}

func New(s *projects.Store, c sbx.Client) Model {
	return Model{store: s, sbx: c, fetching: c != nil, th: theme.New(true), w: 80, h: 24}
}

// fetch runs `sbx ls` in the background and matches the result to the current projects.
func (m Model) fetch() tea.Cmd {
	c, dirs := m.sbx, slices.Clone(m.store.Dirs)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		list, err := c.List(ctx)
		return sandboxesMsg{sbx.Group(list, dirs), err}
	}
}

// refresh starts an `sbx ls` unless there is none to run or one is already running.
func (m *Model) refresh() tea.Cmd {
	if m.sbx == nil || m.fetching {
		return nil
	}
	m.fetching = true
	return m.fetch()
}

// Init asks the terminal for its background (to pick the light or dark theme), loads the
// sandboxes once and starts polling for changes.
func (m Model) Init() tea.Cmd {
	if m.sbx == nil {
		return tea.RequestBackgroundColor
	}
	return tea.Batch(tea.RequestBackgroundColor, m.fetch(), poll())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		m.th = theme.New(msg.IsDark())
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		if m.picker != nil {
			m.picker.SetHeight(m.h - pickerChrome)
		}
	case dirpicker.ChosenMsg:
		m.picker = nil
		if err := m.store.Add(msg.Path); err != nil {
			m.status = m.th.Err("✕ error: " + err.Error())
		} else {
			m.status = m.th.Notice("added " + short(msg.Path))
		}
		cmd := m.refresh() // the new project may already have sandboxes
		return m, cmd
	case dirpicker.CancelMsg:
		m.picker = nil
	case sandboxesMsg:
		m.fetching, m.loaded, m.sbxErr = false, true, msg.err
		if msg.err == nil {
			m.matches = msg.matches
		}
	case pollMsg:
		cmd := m.refresh()
		return m, tea.Batch(cmd, poll())
	case disarmMsg:
		if int(msg) == m.quitArm { // ignore timers from an earlier arming
			m.quitArm = 0
		}
	case tea.KeyPressMsg:
		return m.key(msg)
	}
	return m, nil
}

func (m Model) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		if m.quitArm != 0 {
			return m, tea.Quit
		}
		m.quitSeq++
		m.quitArm = m.quitSeq
		id := m.quitArm
		return m, tea.Tick(quitWindow, func(time.Time) tea.Msg { return disarmMsg(id) })
	}
	m.status = ""
	switch {
	case m.picker != nil:
		p, cmd := m.picker.Update(msg)
		m.picker = &p
		return m, cmd
	case m.confirm:
		switch msg.String() {
		case "left", "right", "h", "l", "tab", "shift+tab":
			m.confirmRemove = !m.confirmRemove
		case "y":
			m.removeSelected()
		case "n", "esc":
			m.confirm = false
		case "enter":
			if m.confirmRemove {
				m.removeSelected()
			}
			m.confirm = false
		}
		return m, nil
	}
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "up", "k":
		m.cursor = max(m.cursor-1, 0)
	case "down", "j":
		m.cursor = min(m.cursor+1, len(m.store.Dirs)-1)
	case "a", "enter":
		if len(m.store.Dirs) == 0 || msg.String() == "a" {
			p := dirpicker.New("")
			p.SetHeight(m.h - pickerChrome)
			m.picker = &p
		}
	case "d":
		m.confirm, m.confirmRemove = len(m.store.Dirs) > 0, false
	case "r":
		cmd := m.refresh()
		return m, cmd
	}
	return m, nil
}

func short(p string) string { return projects.Tilde(p) }

func (m Model) View() tea.View {
	t := m.th
	w, avail := max(m.w, 60), max(m.h-chrome, 8)
	var body, keys string
	switch {
	case m.picker != nil:
		body = m.picker.View(t, w-2)
		keys = dirpicker.Keys(t)
	case m.confirm:
		d := m.store.Dirs[m.cursor]
		body = lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, t.Frame("Remove project?", min(w-2, 56), nil, []string{
			"", " " + short(d), " " + t.Dim("Its files are not touched."), "",
			" " + m.choice(), ""}))
		keys = t.Keys([2]string{"←→", "choose"}, [2]string{"enter", "confirm"}, [2]string{"y/n", "remove/keep"})
	case len(m.store.Dirs) == 0:
		body = lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, lipgloss.JoinVertical(lipgloss.Center,
			t.Mark(), "", t.Dim("Your sandboxes, kept in order."), "",
			t.Dim("Press ")+t.Button(" enter ")+t.Dim(" to add your first project")))
		keys = t.Keys([2]string{"enter", "add a project"}, [2]string{"q", "quit"})
	default:
		body = m.projectPanes(w, avail-2)
		keys = t.Keys([2]string{"↑↓", "move"}, [2]string{"a", "add"}, [2]string{"d", "remove"}, [2]string{"r", "refresh"}, [2]string{"q", "quit"})
	}
	if m.quitArm != 0 {
		keys += "   " + t.Notice("Press ctrl+c again to exit")
	} else if m.status != "" {
		keys += "   " + m.status
	}
	v := tea.NewView(strings.Join([]string{t.Chip("warden"), "", body, "", keys}, "\n"))
	v.AltScreen = true
	return v
}

// projectPanes draws the two panes w cells wide, each rows rows tall inside its border.
func (m Model) projectPanes(w, rows int) string {
	t := m.th
	l := max(24, (w-5)/3)
	r := w - l - 5
	var left []string
	for i, d := range m.store.Dirs {
		if i == m.cursor {
			left = append(left, t.Row(" "+filepath.Base(d), l))
		} else {
			left = append(left, " "+filepath.Base(d))
		}
	}
	d := m.store.Dirs[m.cursor]
	right := append([]string{" " + t.Bold(filepath.Base(d)), " " + t.Dim(short(d)), ""}, m.sandboxLines(d)...)
	n := max(len(left), len(right), rows)
	for len(left) < n {
		left = append(left, "")
	}
	for len(right) < n {
		right = append(right, "")
	}
	return lipgloss.JoinHorizontal(lipgloss.Top,
		t.Frame("Projects", l, nil, left), " ", t.Frame("Details", r, nil, right))
}

// choice draws the dialog's two options; the focused one is filled.
func (m Model) choice() string {
	t := m.th
	return t.Choice("y", "Remove", m.confirmRemove, t.Danger) + "   " + t.Choice("n", "Keep", !m.confirmRemove, t.Accent)
}

// sandboxLines is the Details pane's sandbox section for project directory d.
func (m Model) sandboxLines(d string) []string {
	t := m.th
	head := " " + t.Bold("Sandboxes")
	switch {
	case m.sbx == nil:
		return []string{head, " " + t.Dim("sbx is not connected.")}
	case m.sbxErr != nil && len(m.matches[d]) == 0:
		return []string{head, " " + t.Err("✕ ") + t.Err(m.sbxErr.Error()), " " + t.Dim("Press r to retry.")}
	case !m.loaded:
		return []string{head, " " + t.Dim("Loading…")}
	case len(m.matches[d]) == 0:
		return []string{head, " " + t.Dim("None use this directory.")}
	}
	lines := []string{head}
	for _, x := range m.matches[d] {
		glyph := t.Warn("◐")
		switch x.Status {
		case "running":
			glyph = t.OK("●")
		case "stopped":
			glyph = t.Dim("○")
		}
		line := " " + glyph + " " + x.Name + " " + t.Dim(x.Status+" · "+x.Agent)
		lines = append(lines, line)
	}
	if m.sbxErr != nil { // showing the last good list while the refresh fails
		lines = append(lines, "", " "+t.Err("✕ ")+t.Err(m.sbxErr.Error()))
	}
	return lines
}
