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

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/sbx"
	"github.com/siba-dev/warden/internal/theme"
	"github.com/siba-dev/warden/internal/ui/dirpicker"
	"github.com/siba-dev/warden/internal/ui/kits"
	"github.com/siba-dev/warden/internal/ui/profiles"
)

// screen is a full screen shown instead of home (the kits or profiles screen). It gets every
// key but ctrl+c (and q while it is not typing), and next says where to go: "" to stay,
// "home", "kits" or "profiles".
type screen interface {
	update(tea.Msg) (screen, tea.Cmd)
	view(w, avail int) (body string, keys, right [][2]string, status string)
	next() string
	typing() bool
}

// wrap adapts a sub-screen's value-receiver model to screen.
type wrap[M interface {
	Update(tea.Msg) (M, tea.Cmd)
	View(w, avail int) (string, [][2]string, [][2]string, string)
	Next() string
	Typing() bool
}] struct{ m M }

func (s wrap[M]) update(msg tea.Msg) (screen, tea.Cmd) {
	m, cmd := s.m.Update(msg)
	return wrap[M]{m}, cmd
}
func (s wrap[M]) view(w, avail int) (string, [][2]string, [][2]string, string) {
	return s.m.View(w, avail)
}
func (s wrap[M]) next() string { return s.m.Next() }
func (s wrap[M]) typing() bool { return s.m.Typing() }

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
	store         *config.Store
	th            theme.Theme
	cursor        int
	picker        *dirpicker.Model // non-nil while choosing a directory
	sub           screen           // non-nil while the kits or profiles screen is open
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
	chooser       *chooser                                        // non-nil while picking the selected project's profile
	job           *job                                            // non-nil while a sandbox is being created, updated or removed
	ask           *ask                                            // non-nil while confirming an update or a delete
	seq           int                                             // numbers jobs and sync checks, so a stale result is ignored
	syncs         map[string]*syncState                           // the last sync check per project directory
	syncAfterLoad bool                                            // check the selected project's sandbox when the next sbx ls arrives
	exec          func(tea.ExecCommand, tea.ExecCallback) tea.Cmd // hands the terminal over; nil is tea.Exec (tests replace it)
	log           *jobLog                                         // sbx's output during the running or last job; nil before the first
	logTitle      string                                          // what that job does, such as "updating web-dev-app"
	logResult     string                                          // how it ended, styled; "" while it runs
	logOpen       bool                                            // the log is shown full size
	logBack       int                                             // rows the log is scrolled back from its end
	w, h          int
}

func New(s *config.Store, c sbx.Client) Model {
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
		if m.sub != nil {
			m.sub, _ = m.sub.update(msg)
		}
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
			if len(m.store.Dirs) > 0 {
				d := m.store.Dirs[m.cursor]
				if _, seen := m.syncs[d]; m.syncAfterLoad || !seen {
					m.syncAfterLoad = false
					return m, m.checkSync(d)
				}
			}
		}
	case doneMsg:
		return m.done(msg)
	case launchedMsg:
		return m.launched(msg)
	case syncMsg:
		return m.synced(msg), nil
	case pollMsg:
		cmd := m.refresh()
		return m, tea.Batch(cmd, poll())
	case logMsg:
		return m.logged(msg)
	case disarmMsg:
		if int(msg) == m.quitArm { // ignore timers from an earlier arming
			m.quitArm = 0
		}
	case tea.KeyPressMsg:
		return m.key(msg)
	default:
		if m.sub != nil { // the sub-screen's own results, such as a kit check, and pastes
			var cmd tea.Cmd
			m.sub, cmd = m.sub.update(msg)
			return m, cmd
		}
	}
	return m, nil
}

// open shows the named screen, or home for any other name.
func (m *Model) open(name string) tea.Cmd {
	switch name {
	case "kits":
		k := kits.New(m.store, m.sbx, m.th)
		m.sub = wrap[kits.Model]{k}
		return k.Init()
	case "profiles":
		m.sub = wrap[profiles.Model]{profiles.New(m.store, m.th)}
	default:
		m.sub = nil
	}
	return nil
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
	if msg.String() == "q" && !m.typing() { // q quits from every screen but a text field
		return m, tea.Quit
	}
	switch {
	case m.sub != nil:
		var cmd tea.Cmd
		m.sub, cmd = m.sub.update(msg)
		if n := m.sub.next(); n != "" {
			cmd = tea.Batch(cmd, m.open(n))
		}
		return m, cmd
	case m.picker != nil:
		p, cmd := m.picker.Update(msg)
		m.picker = &p
		return m, cmd
	case m.chooser != nil:
		return m.chooserKey(msg)
	case m.logOpen:
		return m.logKey(msg)
	case m.ask != nil:
		return m.askKey(msg)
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
	case "up", "down":
		old := m.cursor
		if msg.String() == "up" {
			m.cursor = max(m.cursor-1, 0)
		} else {
			m.cursor = min(m.cursor+1, len(m.store.Dirs)-1)
		}
		if m.cursor != old && m.loaded {
			return m, m.checkSync(m.store.Dirs[m.cursor])
		}
	case "a", "enter":
		if len(m.store.Dirs) > 0 && msg.String() == "enter" {
			cmd := m.launch()
			return m, cmd
		}
		p := dirpicker.New("")
		p.SetHeight(m.h - pickerChrome)
		m.picker = &p
	case "d":
		m.confirm, m.confirmRemove = len(m.store.Dirs) > 0, false
	case "r":
		m.syncAfterLoad = true
		cmd := m.refresh()
		return m, cmd
	case "u":
		m.askUpdate()
	case "x":
		m.askDelete()
	case "s":
		m.openChooser()
	case "l":
		m.openLog()
	case "esc":
		if m.job != nil {
			m.job.cancel()
		}
	case "k":
		cmd := m.open("kits")
		return m, cmd
	case "p":
		cmd := m.open("profiles")
		return m, cmd
	}
	return m, nil
}

func short(p string) string { return config.Tilde(p) }

// size is the width and the body height screens draw with.
func (m Model) size() (w, avail int) { return max(m.w, 60), max(m.h-chrome, 8) }

func (m Model) View() tea.View {
	t := m.th
	w, avail := m.size()
	var body string
	var keys, right [][2]string // right: kept flush with the right edge
	status := m.status
	switch {
	case m.sub != nil:
		body, keys, right, status = m.sub.view(w, avail)
	case m.picker != nil:
		body = m.picker.View(t, w-2)
		keys = dirpicker.Keys()
	case m.chooser != nil:
		body = m.chooserView(w, avail)
		keys = [][2]string{{"↑↓", "move"}, {"enter", "choose"}, {"esc", "cancel"}}
	case m.logOpen:
		body = m.logView(w, avail)
		keys = [][2]string{{"↑↓", "scroll"}, {"g/G", "start/end"}, {"esc", "back"}}
	case m.ask != nil:
		body = m.askView(w, avail)
		keys = [][2]string{{"←→", "choose"}, {"enter", "confirm"}, {"y/n", "yes/cancel"}}
		if m.ask.verb == "run" {
			keys = [][2]string{{"←→", "choose"}, {"enter", "confirm"}, {"y", "update"}, {"n", "run as it is"}, {"esc", "cancel"}}
		}
	case m.confirm:
		d := m.store.Dirs[m.cursor]
		body = lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, t.Frame("Remove project?", min(w-2, 56), nil, []string{
			"", " " + short(d), " " + t.Dim("Its files are not touched."), "",
			" " + m.choice(), ""}))
		keys = [][2]string{{"←→", "choose"}, {"enter", "confirm"}, {"y/n", "remove/keep"}}
	case len(m.store.Dirs) == 0:
		body = lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, lipgloss.JoinVertical(lipgloss.Center,
			t.Mark(), "", t.Dim("Your sandboxes, kept in order."), "",
			t.Dim("Press ")+t.Button(" enter ")+t.Dim(" to add your first project")))
		keys, right = [][2]string{{"enter", "add a project"}}, switches
	default:
		body = m.projectPanes(w, avail-2)
		// r (refresh) works but is not shown: the list refreshes on its own every few seconds.
		keys = append([][2]string{{"↑↓", "move"}, {"a", "add"}, {"d", "remove"}, {"s", "profile"}}, m.sandboxKeys()...)
		if m.log != nil {
			keys = append(keys, [2]string{"l", "sbx log"})
		}
		right = switches
		if m.job != nil {
			keys = [][2]string{{"↑↓", "move"}, {"l", "sbx log"}, {"esc", "stop " + m.job.verb}, {"s", "profile"}}
			right = nil
			if status == "" {
				status = t.Warn("◐ " + m.job.verb + " " + m.job.name + "… this can take a few minutes; l shows sbx's output")
			}
		}
	}
	if m.quitArm != 0 {
		status = t.Notice("Press ctrl+c again to exit")
	}
	// Quit is always offered, last on the right: q, or ctrl+c while a text field has the keys.
	if m.typing() {
		right = append(right, [2]string{"ctrl+c", "quit"})
	} else {
		right = append(right, [2]string{"q", "quit"})
	}
	above, help := t.FooterSplit(w, status, keys, right)
	v := tea.NewView(strings.Join([]string{t.Chip("warden"), "", body, above, help}, "\n"))
	v.AltScreen = true
	return v
}

// switches are the keys that open the other screens, shown on the right of the key help
// (before quit, which View adds on every screen).
var switches = [][2]string{{"p", "profiles"}, {"k", "kits"}}

// typing reports whether a text field has the keys, so q is typed rather than quitting.
func (m Model) typing() bool { return m.sub != nil && m.sub.typing() }

// projectPanes draws the two panes w cells wide, each rows rows tall inside its border.
func (m Model) projectPanes(w, rows int) string {
	t := m.th
	names := make([]string, len(m.store.Dirs))
	for i, d := range m.store.Dirs {
		names[i] = filepath.Base(d)
	}
	d := m.store.Dirs[m.cursor]
	right := append([]string{" " + t.Bold(filepath.Base(d)), " " + t.Dim(short(d)), ""}, m.profileLines(d, theme.DetailsWidth(w))...)
	if sl := m.sandboxLines(d); len(sl) > 0 {
		right = append(append(right, ""), sl...)
	}
	return t.Panes("Projects", names, m.cursor, "Details", right, w, rows)
}

// choice draws the dialog's two options; the focused one is filled.
func (m Model) choice() string {
	t := m.th
	return t.Choice("y", "Remove", m.confirmRemove, t.Danger) + "   " + t.Choice("n", "Keep", !m.confirmRemove, t.Accent)
}

// statusGlyph is a sandbox's status as one colored mark.
func (m Model) statusGlyph(status string) string {
	switch status {
	case "running":
		return m.th.OK("●")
	case "stopped":
		return m.th.Dim("○")
	}
	return m.th.Warn("◐")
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
	// The profile's own sandbox is shown in the profile section, so it is left out here.
	own, _ := m.target(d)
	lines := []string{head}
	for _, x := range m.matches[d] {
		if x.Name != own.Name {
			lines = append(lines, " "+m.statusGlyph(x.Status)+" "+x.Name+" "+t.Dim(x.Status+" · "+x.Agent))
		}
	}
	if len(lines) == 1 {
		lines = nil
	}
	if m.sbxErr != nil { // showing the last good list while the refresh fails
		lines = append(lines, "", " "+t.Err("✕ ")+t.Err(m.sbxErr.Error()))
	}
	return lines
}
