package ui

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/siba-dev/warden/internal/config"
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
		return syncMsg{d, seq, name, syncStatus(context.Background(), c, name, p)}
	}
}

// syncStatus gathers what kitsync.Check compares. The kits are inspected before `template ls`,
// because inspecting a local kit may build its image.
func syncStatus(ctx context.Context, c sbx.Client, name string, p config.Profile) kitsync.Status {
	in := kitsync.Input{Profile: &p, Current: map[string]kitsync.Current{}}
	for _, id := range append([]string{p.Workload}, p.Mixins...) {
		img, err := c.KitImage(ctx, id)
		in.Current[id] = kitsync.Current{Image: img, Err: err}
	}
	ins, err := c.Inspect(ctx, name)
	if err != nil {
		return kitsync.Status{State: kitsync.Unknown, Reason: "sbx inspect: " + err.Error()}
	}
	if in.Templates, err = c.Templates(ctx); err != nil {
		return kitsync.Status{State: kitsync.Unknown, Reason: "sbx template ls: " + err.Error()}
	}
	in.Refs = ins.Kits
	in.Applied, in.AppliedErr = sbx.AppliedKits(ins, in.Templates)
	return kitsync.Check(in)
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

// others are project d's sandboxes whose name is not the one its profile gives.
func (m Model) others(d string) []sbx.Sandbox {
	name := m.sandboxName(d)
	var out []sbx.Sandbox
	for _, x := range m.matches[d] {
		if x.Name != name {
			out = append(out, x)
		}
	}
	return out
}

// target is the sandbox u and x act on: the one with the expected name, or else the project's
// only sandbox. ok is false when there is none, or several and none has the expected name.
func (m Model) target(d string) (sbx.Sandbox, bool) {
	name := m.sandboxName(d)
	for _, x := range m.matches[d] {
		if name != "" && x.Name == name {
			return x, true
		}
	}
	if len(m.matches[d]) == 1 {
		return m.matches[d][0], true
	}
	return sbx.Sandbox{}, false
}

// ask is the confirm dialog of an update or a delete.
type ask struct {
	verb    string // "update" or "delete"
	dir     string
	old     sbx.Sandbox
	newName string   // update: the name it is recreated under
	lines   []string // what changes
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
		if len(m.matches[d]) == 0 {
			fail("no sandbox to update: press c to create " + name)
		} else {
			fail("several sandboxes use this project and none is " + name + ": remove the extra ones with sbx rm")
		}
		return
	}
	a := &ask{verb: "update", dir: d, old: old, newName: name}
	if old.Name != name {
		a.lines = []string{old.Name + " does not match the profile; it is recreated as " + name}
	} else {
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
		if len(m.matches[d]) == 0 {
			m.status = m.th.Err("✕ this project has no sandbox")
		} else {
			m.status = m.th.Err("✕ several sandboxes use this project and none is warden's: remove them with sbx rm")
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
	case "n", "esc":
		m.ask = nil
	case "y":
		return m.confirmAsk()
	case "enter":
		if a.yes {
			return m.confirmAsk()
		}
		m.ask = nil
	}
	return m, nil
}

func (m Model) confirmAsk() (tea.Model, tea.Cmd) {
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
	if a.verb == "update" {
		body = append(body, " "+t.Bold("Recreate "+a.old.Name)+t.Dim(" for "+short(a.dir)), "")
		for _, l := range a.lines {
			body = append(body, theme.Wrap(t.Dim("· "+l), inner-1)...)
		}
		body = append(body, "")
		body = append(body, theme.Wrap(t.Warn("It is removed and created again from the profile. Everything outside the workspace is lost."), inner-1)...)
	} else {
		body = append(body, " "+t.Bold("Remove "+a.old.Name)+t.Dim(" for "+short(a.dir)), "")
		body = append(body, theme.Wrap(t.Warn("Everything outside the workspace is lost. The project's files are not touched."), inner-1)...)
	}
	if a.old.Status == "running" {
		body = append(body, theme.Wrap(t.Warn("It is running and will be stopped."), inner-1)...)
	}
	label := "Update"
	if a.verb == "delete" {
		label = "Remove"
	}
	body = append(body, "", " "+t.Choice("y", label, a.yes, t.Danger)+"   "+t.Choice("n", "Cancel", !a.yes, t.Accent), "")
	title := "Update sandbox?"
	if a.verb == "delete" {
		title = "Remove sandbox?"
	}
	return lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, t.Frame(title, inner, nil, body))
}

// sandboxKeys are the key hints for the selected project's sandbox, only those that apply:
// c without one, u and x with one.
func (m Model) sandboxKeys() [][2]string {
	if len(m.store.Dirs) == 0 || !m.loaded {
		return nil
	}
	d := m.store.Dirs[m.cursor]
	if _, ok := m.target(d); ok {
		if m.store.ProfileOf(d) != "" {
			return [][2]string{{"u", "update"}, {"x", "delete"}}
		}
		return [][2]string{{"x", "delete"}}
	}
	if m.store.ProfileOf(d) != "" && len(m.matches[d]) == 0 {
		return [][2]string{{"c", "create"}}
	}
	return nil
}
