package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/kitsync"
	"github.com/siba-dev/warden/internal/sbx"
	"github.com/siba-dev/warden/internal/theme"
)

// This file has the home screen's sandbox work: the project's profile (s), and updating (u)
// and deleting (x) its sandbox. Running it (enter) is in launch.go.

// chooser is the dialog that picks the selected project's profile. Entry 0 is "none".
type chooser struct{ cursor int }

// job is an update or delete in flight. verb is "updating" or "removing".
type job struct {
	seq    int
	verb   string
	name   string
	cancel context.CancelFunc
}

// doneMsg is the result of a job.
type doneMsg struct {
	seq  int
	verb string
	name string
	err  error
}

// sandboxName is the name of project d's sandbox, or "" when d has no profile or the name would be empty.
func (m Model) sandboxName(d string) string {
	if p := m.store.ProfileOf(d); p != "" {
		return kitsync.SandboxName(p, d)
	}
	return ""
}

// clashes maps each project to the other projects whose sandbox would get the same name.
func (m Model) clashes() map[string][]string {
	names := map[string]string{}
	for _, d := range m.store.Dirs {
		names[d] = m.sandboxName(d)
	}
	return kitsync.Clashes(names)
}

// openChooser starts the profile dialog on the project's current profile.
func (m *Model) openChooser() {
	if len(m.store.Dirs) == 0 {
		return
	}
	if len(m.store.Profiles) == 0 {
		m.status = m.th.Warn("◐ no profiles yet: press p to add one")
		return
	}
	c := chooser{}
	cur := m.store.ProfileOf(m.store.Dirs[m.cursor])
	for i, p := range m.store.Profiles {
		if strings.EqualFold(p.Name, cur) {
			c.cursor = i + 1
		}
	}
	m.chooser = &c
}

func (m Model) chooserKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	c := m.chooser
	switch msg.String() {
	case "up":
		c.cursor = max(c.cursor-1, 0)
	case "down":
		c.cursor = min(c.cursor+1, len(m.store.Profiles))
	case "esc":
		m.chooser = nil
	case "enter":
		d, name := m.store.Dirs[m.cursor], ""
		if c.cursor > 0 {
			name = m.store.Profiles[c.cursor-1].Name
		}
		m.chooser = nil
		was, before := m.store.ProfileOf(d), m.sandboxName(d)
		if err := m.store.Assign(d, name); err != nil {
			m.status = m.th.Err("✕ " + err.Error())
			return m, nil
		}
		if name == "" {
			m.status = m.th.Notice(short(d) + " has no profile now")
		} else {
			m.status = m.th.Notice(short(d) + " uses " + name)
		}
		m.askSwitch(d, was, before)
		return m, m.checkSync(d)
	}
	return m, nil
}

// askSwitch asks, after project d switched away from profile was, whether to remove the
// sandbox that profile gave it (called old). Keeping it is fine: switching back finds it again.
func (m *Model) askSwitch(d, was, old string) {
	x, ok := m.sandboxOf(d, old)
	if !ok || old == m.sandboxName(d) || m.job != nil {
		return
	}
	now := "no profile"
	if p := m.store.ProfileOf(d); p != "" {
		now = p
	}
	m.ask = &ask{verb: "delete", dir: d, old: x, keep: true, lines: []string{
		"It was made from profile " + was + "; the project uses " + now + " now.",
		"Keep it to switch back to it later.",
	}}
}

func (m Model) chooserView(w, avail int) string {
	t := m.th
	items := []string{t.Dim("none")}
	for _, p := range m.store.Profiles {
		items = append(items, p.Name)
	}
	inner := min(w-2, 56)
	d := m.store.Dirs[m.cursor]
	body := append([]string{"", " " + short(d), ""}, t.List(items, m.chooser.cursor, inner, min(len(items), avail-8))...)
	body = append(body, "", " "+t.Dim("The sandbox is named <profile>-<folder>."), "")
	return lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, t.Frame("Profile", inner, nil, body))
}

func specFor(name, d string, p config.Profile) sbx.CreateSpec {
	return sbx.CreateSpec{Name: name, Workload: p.Workload, Project: d, Mixins: append([]string(nil), p.Mixins...)}
}

// startJob runs work in the background as the one job, cancellable with esc. What sbx prints
// meanwhile goes to a new log (l shows it).
func (m *Model) startJob(verb, name string, work func(context.Context) error) tea.Cmd {
	m.seq++
	ctx, cancel := context.WithCancel(context.Background())
	m.job = &job{seq: m.seq, verb: verb, name: name, cancel: cancel}
	l := newJobLog()
	m.log, m.logTitle, m.logResult, m.logBack = l, verb+" "+name, "", 0
	ctx = sbx.WithLog(ctx, l)
	seq := m.seq
	return tea.Batch(func() tea.Msg {
		defer cancel()
		err := work(ctx)
		close(l.done)
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return doneMsg{seq, verb, name, err}
	}, waitLog(l))
}

// createSandbox checks every kit with `sbx kit inspect` first, so a broken kit stops it before
// anything is removed or created. Then it removes sandbox old, if given (an update), and runs
// `sbx create`.
func createSandbox(ctx context.Context, c sbx.Client, old string, spec sbx.CreateSpec) error {
	for _, id := range append([]string{spec.Workload}, spec.Mixins...) {
		if _, err := c.KitImage(ctx, id); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("kit %s: %w", config.Tilde(id), err)
		}
	}
	if old != "" {
		if err := c.Remove(ctx, old); err != nil {
			return fmt.Errorf("removing %s: %w", old, err)
		}
	}
	return c.Create(ctx, spec)
}

var pastTense = map[string]string{"updating": "updated", "removing": "removed"}

func (m Model) done(msg doneMsg) (tea.Model, tea.Cmd) {
	if m.job == nil || msg.seq != m.job.seq {
		return m, nil
	}
	m.job = nil
	switch {
	case errors.Is(msg.err, context.Canceled):
		m.status = m.th.Warn("◐ stopped " + msg.verb + " " + msg.name + "; check sbx ls for what is left")
		m.logResult = m.th.Warn("◐ stopped")
	case msg.err != nil:
		m.status = m.th.Err("✕ "+msg.name+": "+msg.err.Error()) + m.th.Dim(" · l shows sbx's output")
		m.logResult = m.th.Err("✕ failed")
	default:
		m.status = m.th.OK("✓ " + pastTense[msg.verb] + " " + msg.name)
		m.logResult = m.th.OK("✓ " + pastTense[msg.verb])
	}
	m.syncAfterLoad = true
	cmd := m.refresh()
	return m, cmd
}

// profileLines is the Details pane's profile section for project d.
func (m Model) profileLines(d string, w int) []string {
	t := m.th
	pn := m.store.ProfileOf(d)
	switch {
	case pn == "":
		return []string{" " + t.Bold("Profile") + "  " + t.Dim("none · press s to choose one")}
	case !m.hasProfile(pn):
		return []string{" " + t.Bold("Profile") + "  " + pn + " " + t.Warn("◐ removed")}
	}
	lines := []string{" " + t.Bold("Profile") + "  " + pn}
	name := m.sandboxName(d)
	switch others := m.clashes()[d]; {
	case name == "":
		lines = append(lines, theme.Wrap(t.Err("✕ no sandbox name: the profile or folder name has no letters or digits"), w)...)
	case len(others) > 0:
		lines = append(lines, theme.Wrap(t.Err("✕ "+name+" is also the sandbox name of "+shortList(others)+": rename a folder or choose another profile"), w)...)
	case m.job != nil && m.job.name == name:
		lines = append(lines, " "+t.Warn("◐ "+m.job.verb+" "+name+"…"))
	case m.loaded && m.hasSandbox(d, name):
		x, _ := m.sandboxOf(d, name)
		sl := m.syncLines(d, name, w)
		sl[0] = " " + m.statusGlyph(x.Status) + " " + name + " " + t.Dim(x.Status+" ·") + strings.TrimPrefix(sl[0], " "+name)
		lines = append(lines, sl...)
	case m.loaded:
		lines = append(lines, " "+t.Dim(name+" · not created · press enter to run"))
	}
	return lines
}

func (m Model) hasProfile(name string) bool { _, ok := m.store.Profile(name); return ok }

func (m Model) hasSandbox(d, name string) bool {
	for _, x := range m.matches[d] {
		if x.Name == name {
			return true
		}
	}
	return false
}

func shortList(dirs []string) string {
	s := make([]string, len(dirs))
	for i, d := range dirs {
		s[i] = short(d)
	}
	return strings.Join(s, ", ")
}
