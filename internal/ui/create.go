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

// This file has the home screen's profile assignment (s) and sandbox creation (c).

// chooser is the dialog that picks the selected project's profile. Entry 0 is "none".
type chooser struct{ cursor int }

// job is a sandbox creation in flight.
type job struct {
	seq    int
	name   string
	cancel context.CancelFunc
}

// createdMsg is the result of a creation.
type createdMsg struct {
	seq  int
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
		if err := m.store.Assign(d, name); err != nil {
			m.status = m.th.Err("✕ " + err.Error())
		} else if name == "" {
			m.status = m.th.Notice(short(d) + " has no profile now")
		} else {
			m.status = m.th.Notice(short(d) + " uses " + name)
		}
	}
	return m, nil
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

// create starts creating the selected project's sandbox, after checking what can be checked
// here: a profile that exists, kits in the catalog, a usable name that no other project's
// sandbox would get, and no sandbox of that name yet.
func (m *Model) create() tea.Cmd {
	if len(m.store.Dirs) == 0 || m.sbx == nil {
		return nil
	}
	t, d := m.th, m.store.Dirs[m.cursor]
	fail := func(s string) tea.Cmd { m.status = t.Err("✕ " + s); return nil }
	if m.job != nil {
		return fail("already creating " + m.job.name)
	}
	pn := m.store.ProfileOf(d)
	if pn == "" {
		return fail("this project has no profile: press s to choose one")
	}
	p, ok := m.store.Profile(pn)
	if !ok {
		return fail("profile " + pn + " was removed: press s to choose another")
	}
	if miss := m.store.MissingKits(p); len(miss) > 0 {
		return fail("profile " + p.Name + " uses kits that are not in the catalog: " + strings.Join(miss, ", "))
	}
	name := m.sandboxName(d)
	if name == "" {
		return fail("the profile or folder name has no letters or digits for a sandbox name")
	}
	if others := m.clashes()[d]; len(others) > 0 {
		return fail(name + " would also be the sandbox of " + shortList(others) + ": rename a folder or choose another profile")
	}
	for _, x := range m.matches[d] {
		if x.Name == name {
			return fail(name + " already exists")
		}
	}

	m.seq++
	ctx, cancel := context.WithCancel(context.Background())
	m.job = &job{seq: m.seq, name: name, cancel: cancel}
	spec := sbx.CreateSpec{Name: name, Workload: p.Workload, Project: d, Mixins: append([]string(nil), p.Mixins...)}
	c, seq := m.sbx, m.seq
	return func() tea.Msg {
		defer cancel()
		return createdMsg{seq, name, createSandbox(ctx, c, spec)}
	}
}

// createSandbox checks every kit with `sbx kit inspect` first, so a broken kit stops it before
// anything is created, then runs `sbx create`.
func createSandbox(ctx context.Context, c sbx.Client, spec sbx.CreateSpec) error {
	for _, id := range append([]string{spec.Workload}, spec.Mixins...) {
		if _, err := c.KitImage(ctx, id); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("kit %s: %w", config.Tilde(id), err)
		}
	}
	err := c.Create(ctx, spec)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (m Model) created(msg createdMsg) (tea.Model, tea.Cmd) {
	if m.job == nil || msg.seq != m.job.seq {
		return m, nil
	}
	m.job = nil
	switch {
	case errors.Is(msg.err, context.Canceled):
		m.status = m.th.Warn("◐ stopped creating " + msg.name + "; check sbx ls for a half-made sandbox")
	case msg.err != nil:
		m.status = m.th.Err("✕ " + msg.name + ": " + msg.err.Error())
	default:
		m.status = m.th.OK("✓ created " + msg.name)
	}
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
		lines = append(lines, " "+t.Warn("◐ creating "+name+"…"))
	case m.loaded && !m.hasSandbox(d, name):
		lines = append(lines, " "+t.Dim(name+" · not created · press c"))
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
