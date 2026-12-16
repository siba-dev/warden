package ui

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/siba-dev/warden/internal/kitsync"
	"github.com/siba-dev/warden/internal/sbx"
	"github.com/siba-dev/warden/internal/theme"
)

// syncState is the last sync check of a project's sandbox.
type syncState struct {
	seq      int
	name     string // the sandbox it is about
	checking bool
	done     bool // st holds a result
	st       kitsync.Status
}

// syncMsg is the result of a sync check.
type syncMsg struct {
	dir  string
	seq  int
	name string
	st   kitsync.Status
}

// checkSync starts a sync check of project d's sandbox, if it has a profile and the sandbox
// exists. It runs `sbx kit inspect` for every kit (which may build one), so it runs when a
// project is selected, on r and after a job, not on every poll.
func (m *Model) checkSync(d string) tea.Cmd {
	name := m.sandboxName(d)
	if m.sbx == nil || name == "" || !m.hasSandbox(d, name) {
		return nil
	}
	p, ok := m.store.Profile(m.store.ProfileOf(d))
	if !ok {
		return nil
	}
	if m.syncs == nil {
		m.syncs = map[string]*syncState{}
	}
	m.seq++
	old := m.syncs[d]
	s := &syncState{seq: m.seq, name: name, checking: true}
	if old != nil && old.name == name && old.done { // keep showing the last result meanwhile
		s.done, s.st = true, old.st
	}
	m.syncs[d] = s
	c, seq := m.sbx, m.seq
	return func() tea.Msg {
		return syncMsg{d, seq, name, kitsync.Gather(context.Background(), c, name, p)}
	}
}

func (m Model) synced(msg syncMsg) Model {
	if s := m.syncs[msg.dir]; s != nil && s.seq == msg.seq {
		m.syncs[msg.dir] = &syncState{seq: s.seq, name: msg.name, done: true, st: msg.st}
	}
	return m
}

// syncLines show the status of sandbox name of project d.
func (m Model) syncLines(d, name string, w int) []string {
	t := m.th
	s := m.syncs[d]
	if s == nil || s.name != name || !s.done {
		return []string{" " + name + " " + t.Dim("· checking…")}
	}
	more := ""
	if s.checking {
		more = t.Dim(" · checking again…")
	}
	switch s.st.State {
	case kitsync.InSync:
		return []string{" " + name + " " + t.OK("✓ in sync") + more}
	case kitsync.OutOfDate:
		lines := []string{" " + name + " " + t.Warn("⟳ out of date · press u") + more}
		for _, c := range s.st.Changes {
			lines = append(lines, theme.Wrap(t.Dim("  "+short(c.String())), w)...)
		}
		return lines
	default:
		return append([]string{" " + name + " " + t.Warn("? status unknown") + more}, theme.Wrap(t.Dim(s.st.Reason), w)...)
	}
}

// target is the sandbox u and x act on: the one named <profile>-<folder>. A project may have
// other sandboxes, for example from another profile it used before; warden leaves those alone.
func (m Model) target(d string) (sbx.Sandbox, bool) {
	return m.sandboxOf(d, m.sandboxName(d))
}

// sandboxOf is project d's sandbox called name, if there is one.
func (m Model) sandboxOf(d, name string) (sbx.Sandbox, bool) {
	for _, x := range m.matches[d] {
		if name != "" && x.Name == name {
			return x, true
		}
	}
	return sbx.Sandbox{}, false
}

// ask is the confirm dialog of an update or a delete.
type ask struct {
	verb    string // "update", "delete" or "run" (update before running?)
	dir     string
	old     sbx.Sandbox
	newName string   // update: the name it is recreated under
	lines   []string // update: what changes; delete: why it is asked
	keep    bool     // delete after a profile switch: the cancel choice reads "Keep"
	yes     bool     // focus on the destructive choice; starts on cancel
}

// askUpdate opens the update dialog for the selected project's sandbox.
func (m *Model) askUpdate() {
	if len(m.store.Dirs) == 0 {
		return
	}
	t, d := m.th, m.store.Dirs[m.cursor]
	fail := func(s string) { m.status = t.Err("✕ " + s) }
	switch {
	case m.job != nil:
		fail("already " + m.job.verb + " " + m.job.name)
		return
	case m.store.ProfileOf(d) == "":
		fail("this project has no profile: press s to choose one")
		return
	case !m.hasProfile(m.store.ProfileOf(d)):
		fail("profile " + m.store.ProfileOf(d) + " was removed: press s to choose another")
		return
	}
	name := m.sandboxName(d)
	if name == "" {
		fail("the profile or folder name has no letters or digits for a sandbox name")
		return
	}
	if others := m.clashes()[d]; len(others) > 0 {
		fail(name + " would also be the sandbox of " + shortList(others) + ": rename a folder or choose another profile")
		return
	}
	old, ok := m.target(d)
	if !ok {
		fail("no sandbox " + name + " to update: press enter to create and run it")
		return
	}
	a := &ask{verb: "update", dir: d, old: old, newName: name}
	s := m.syncs[d]
	switch {
	case s == nil || !s.done || s.name != name:
		fail("the status is not known yet: wait for the check or press r")
		return
	case s.st.State == kitsync.InSync:
		fail(name + " is in sync; nothing to update")
		return
	case s.st.State == kitsync.OutOfDate:
		for _, c := range s.st.Changes {
			a.lines = append(a.lines, short(c.String()))
		}
	default:
		a.lines = []string{"Its status is unknown: " + s.st.Reason}
	}
	m.ask = a
}

// askDelete opens the delete dialog for the selected project's sandbox.
func (m *Model) askDelete() {
	if len(m.store.Dirs) == 0 {
		return
	}
	d := m.store.Dirs[m.cursor]
	if m.job != nil {
		m.status = m.th.Err("✕ already " + m.job.verb + " " + m.job.name)
		return
	}
	old, ok := m.target(d)
	if !ok {
		if name := m.sandboxName(d); name != "" {
			m.status = m.th.Err("✕ no sandbox " + name + " to delete")
		} else {
			m.status = m.th.Err("✕ this project has no profile, so warden manages no sandbox for it")
		}
		return
	}
	m.ask = &ask{verb: "delete", dir: d, old: old}
}

func (m Model) askKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	a := m.ask
	switch msg.String() {
	case "left", "right", "h", "l", "tab", "shift+tab":
		a.yes = !a.yes
	case "esc":
		m.ask = nil
	case "n":
		if a.verb == "run" { // n runs it as it is; only esc cancels
			return m.confirmRun(false)
		}
		m.ask = nil
	case "y":
		return m.confirmAsk()
	case "enter":
		if a.yes || a.verb == "run" {
			if a.verb == "run" {
				return m.confirmRun(a.yes)
			}
			return m.confirmAsk()
		}
		m.ask = nil
	}
	return m, nil
}

func (m Model) confirmAsk() (tea.Model, tea.Cmd) {
	if m.ask.verb == "run" {
		return m.confirmRun(true)
	}
	a, c := m.ask, m.sbx
	m.ask = nil
	if a.verb == "delete" {
		old := a.old.Name
		return m, m.startJob("removing", old, func(ctx context.Context) error { return c.Remove(ctx, old) })
	}
	p, ok := m.store.Profile(m.store.ProfileOf(a.dir))
	if !ok {
		m.status = m.th.Err("✕ the profile was removed")
		return m, nil
	}
	spec, old := specFor(a.newName, a.dir, p), a.old.Name
	return m, m.startJob("updating", a.newName, func(ctx context.Context) error { return createSandbox(ctx, c, old, spec) })
}

func (m Model) askView(w, avail int) string {
	t, a := m.th, m.ask
	inner := min(w-2, 64)
	body := []string{""}
	if a.verb == "update" || a.verb == "run" {
		head := "Recreate " + a.old.Name
		if a.verb == "run" {
			head = a.old.Name + " is out of date"
		}
		body = append(body, " "+t.Bold(head)+t.Dim(" for "+short(a.dir)), "")
		for _, l := range a.lines {
			body = append(body, theme.Wrap(t.Dim("· "+l), inner-1)...)
		}
		body = append(body, "")
		warn := "It is removed and created again from the profile. Everything outside the workspace is lost."
		if a.verb == "run" {
			warn = "Updating removes it and creates it again from the profile, then runs it. Everything outside the workspace is lost."
		}
		body = append(body, theme.Wrap(t.Warn(warn), inner-1)...)
	} else {
		body = append(body, " "+t.Bold("Remove "+a.old.Name)+t.Dim(" for "+short(a.dir)), "")
		for _, l := range a.lines {
			body = append(body, theme.Wrap(t.Dim(l), inner-1)...)
		}
		if len(a.lines) > 0 {
			body = append(body, "")
		}
		body = append(body, theme.Wrap(t.Warn("Everything outside the workspace is lost. The project's files are not touched."), inner-1)...)
	}
	if a.old.Status == "running" {
		body = append(body, theme.Wrap(t.Warn("It is running and will be stopped."), inner-1)...)
	}
	label, cancel := "Update", "Cancel"
	switch a.verb {
	case "delete":
		label = "Remove"
	case "run":
		label, cancel = "Update and run", "Run as it is"
	}
	if a.keep {
		cancel = "Keep"
	}
	body = append(body, "", " "+t.Choice("y", label, a.yes, t.Danger)+"   "+t.Choice("n", cancel, !a.yes, t.Accent), "")
	title := "Update sandbox?"
	switch a.verb {
	case "delete":
		title = "Remove sandbox?"
	case "run":
		title = "Update before running?"
	}
	return lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, t.Frame(title, inner, nil, body))
}

// sandboxKeys are the key hints for the selected project's sandbox, only those that apply:
// enter (run) whenever the project has a sandbox name, x with a sandbox, and u only when the
// last check found it out of date.
func (m Model) sandboxKeys() [][2]string {
	if len(m.store.Dirs) == 0 || !m.loaded {
		return nil
	}
	d := m.store.Dirs[m.cursor]
	if _, ok := m.target(d); ok {
		if s := m.syncs[d]; s != nil && s.done && s.name == m.sandboxName(d) && s.st.State == kitsync.OutOfDate {
			return [][2]string{{"enter", "run"}, {"u", "update"}, {"x", "delete"}}
		}
		return [][2]string{{"enter", "run"}, {"x", "delete"}}
	}
	if m.sandboxName(d) != "" {
		return [][2]string{{"enter", "run"}}
	}
	return nil
}
