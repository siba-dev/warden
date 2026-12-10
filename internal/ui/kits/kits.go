// Package kits is the kit catalog screen: a list of kits, their details, and forms to add,
// edit and remove them.
package kits

import (
	"context"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/sbx"
	"github.com/siba-dev/warden/internal/theme"
	"github.com/siba-dev/warden/internal/ui/form"
)

// Form fields.
const (
	fRef = iota
	fName
	fDesc
)

type mode int

const (
	listing    mode = iota
	editing         // the add or edit form is open
	confirming      // asking whether to remove the selected kit
)

// checkedMsg carries a CheckKit result. seq tells a form submit apart from the checks run on open.
type checkedMsg struct {
	seq int    // 0 for a background check
	ref string // what was checked
	r   sbx.KitCheck
}

type Model struct {
	store         *config.Store
	sbx           sbx.Client
	th            theme.Theme
	cursor        int
	mode          mode
	form          form.Model
	adding        bool // the form adds a kit (otherwise it edits the selected one)
	checking      int  // seq of the submit being checked, 0 if none
	seq           int
	formErr       string
	confirmRemove bool
	checks        map[string]sbx.KitCheck // last check result per kit id
	status        string
	next          string
}

func New(s *config.Store, c sbx.Client, t theme.Theme) Model {
	return Model{store: s, sbx: c, th: t, checks: map[string]sbx.KitCheck{}}
}

// Next is where the user asked to go: "" to stay, "home" to leave.
func (m Model) Next() string { return m.next }

// Init checks every local kit in the background, so the details show whether each still loads.
func (m Model) Init() tea.Cmd {
	var cmds []tea.Cmd
	for _, k := range m.store.Kits {
		cmds = append(cmds, m.check(k.ID, 0))
	}
	return tea.Batch(cmds...)
}

func (m Model) check(ref string, seq int) tea.Cmd {
	c := m.sbx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return checkedMsg{seq, ref, sbx.CheckKit(ctx, c, ref)}
	}
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		m.th = theme.New(msg.IsDark())
		m.form.SetTheme(m.th)
	case checkedMsg:
		return m.checked(msg), nil
	case tea.KeyPressMsg:
		return m.key(msg)
	case tea.PasteMsg:
		if m.mode == editing {
			var cmd tea.Cmd
			m.form, cmd = m.form.Update(msg)
			return m, cmd
		}
	}
	return m, nil
}

func (m Model) checked(msg checkedMsg) Model {
	if msg.seq == 0 {
		m.checks[msg.ref] = msg.r
		return m
	}
	if msg.seq != m.checking || m.mode != editing {
		return m // the form was closed or submitted again since
	}
	m.checking = 0
	if msg.r.Err != nil {
		m.formErr = m.th.Err("✕ " + msg.r.Err.Error())
		return m
	}
	k := config.Kit{ID: msg.r.ID, Name: m.form.Value(fName), Description: m.form.Value(fDesc)}
	if err := m.store.AddKit(k); err != nil {
		m.formErr = m.th.Err("✕ " + err.Error())
		return m
	}
	m.checks[k.ID] = msg.r
	m.mode, m.cursor = listing, len(m.store.Kits)-1
	if msg.r.Verified {
		m.status = m.th.OK("✓ added " + k.Name + ", verified")
	} else {
		m.status = m.th.Warn("◐ added " + k.Name + ", not verified")
	}
	return m
}

func (m Model) key(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	m.status = ""
	switch m.mode {
	case editing:
		return m.formKey(msg)
	case confirming:
		switch msg.String() {
		case "left", "right", "h", "l", "tab", "shift+tab":
			m.confirmRemove = !m.confirmRemove
		case "y":
			m.remove()
		case "n", "esc":
			m.mode = listing
		case "enter":
			if m.confirmRemove {
				m.remove()
			}
			m.mode = listing
		}
		return m, nil
	}
	switch msg.String() {
	case "esc":
		m.next = "home"
	case "up":
		m.cursor = max(m.cursor-1, 0)
	case "down":
		m.cursor = max(min(m.cursor+1, len(m.store.Kits)-1), 0)
	case "a":
		m.openForm(true)
	case "enter":
		if len(m.store.Kits) == 0 {
			m.openForm(true)
		}
	case "e":
		if len(m.store.Kits) > 0 {
			m.openForm(false)
		}
	case "d":
		if len(m.store.Kits) == 0 {
			break
		}
		if users := m.usedBy(m.store.Kits[m.cursor].ID); len(users) > 0 {
			m.status = m.th.Err("✕ used by " + strings.Join(users, ", ") + ": remove it from those profiles first")
			break
		}
		m.mode, m.confirmRemove = confirming, false
	}
	return m, nil
}

func (m *Model) remove() {
	k := m.store.Kits[m.cursor]
	if err := m.store.RemoveKit(k.ID); err != nil {
		m.status = m.th.Err("✕ " + err.Error())
	} else {
		delete(m.checks, k.ID)
		m.status = m.th.Notice("removed " + k.Name)
	}
	m.cursor = max(min(m.cursor, len(m.store.Kits)-1), 0)
	m.mode = listing
}

func (m *Model) openForm(add bool) {
	m.form = form.New(m.th, "Kit", "Name", "Description")
	m.form.SetPlaceholder(fRef, "~/kits/python or ghcr.io/org/kit:1")
	m.form.SetPlaceholder(fName, "shown in lists")
	m.form.SetPlaceholder(fDesc, "optional")
	m.adding, m.mode, m.formErr, m.checking = add, editing, "", 0
	if !add {
		k := m.store.Kits[m.cursor]
		m.form.SetValue(fRef, config.Tilde(k.ID))
		m.form.SetValue(fName, k.Name)
		m.form.SetValue(fDesc, k.Description)
		m.form.Lock(fRef) // the id is the kit's key and cannot change
	}
}

func (m Model) formKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode, m.checking = listing, 0
		return m, nil
	case "enter":
		return m.submit()
	}
	var cmd tea.Cmd
	m.form, cmd = m.form.Update(msg)
	return m, cmd
}

func (m Model) submit() (Model, tea.Cmd) {
	if m.checking != 0 {
		return m, nil
	}
	if m.form.Value(fName) == "" {
		m.formErr = m.th.Err("✕ the name is required")
		return m, nil
	}
	if !m.adding {
		k := m.store.Kits[m.cursor]
		k.Name, k.Description = m.form.Value(fName), m.form.Value(fDesc)
		if err := m.store.UpdateKit(k); err != nil {
			m.formErr = m.th.Err("✕ " + err.Error())
			return m, nil
		}
		m.mode, m.status = listing, m.th.Notice("saved "+k.Name)
		return m, nil
	}
	id, _, err := sbx.NormalizeKit(m.form.Value(fRef))
	if err != nil {
		m.formErr = m.th.Err("✕ " + err.Error())
		return m, nil
	}
	if _, ok := m.store.Kit(id); ok {
		m.formErr = m.th.Err("✕ this kit is already in the catalog")
		return m, nil
	}
	m.seq++
	m.checking, m.formErr = m.seq, m.th.Warn("◐ Checking…")
	cmd := m.check(id, m.seq)
	return m, cmd
}

// usedBy names the profiles that use kit id.
func (m Model) usedBy(id string) []string {
	var out []string
	for _, p := range m.store.Profiles {
		if slices.Contains(p.Kits, id) {
			out = append(out, p.Name)
		}
	}
	return out
}

// View returns the body, avail rows tall and w cells wide, the key help and a status.
func (m Model) View(w, avail int) (body string, keys [][2]string, status string) {
	t := m.th
	switch {
	case m.mode == editing:
		return m.formView(w, avail), [][2]string{{"tab", "next field"}, {"enter", "save"}, {"esc", "cancel"}}, ""
	case m.mode == confirming:
		k := m.store.Kits[m.cursor]
		body = lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, t.Frame("Remove kit?", min(w-2, 56), nil, form.Fit([]string{
			"", " " + k.Name, " " + t.Dim(config.Tilde(k.ID)), " " + t.Dim("The kit itself is not touched."), "",
			" " + t.Choice("y", "Remove", m.confirmRemove, t.Danger) + "   " + t.Choice("n", "Keep", !m.confirmRemove, t.Accent), ""}, avail-2)))
		return body, [][2]string{{"←→", "choose"}, {"enter", "confirm"}, {"y/n", "remove/keep"}}, ""
	case len(m.store.Kits) == 0:
		body = lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, lipgloss.JoinVertical(lipgloss.Center, form.Fit([]string{
			t.Bold("No kits yet"), "",
			t.Dim("A kit adds tools, settings or network access to a sandbox."),
			t.Dim("Profiles pick their kits from this catalog."), "",
			t.Dim("Press ") + t.Button(" a ") + t.Dim(" to add your first kit")}, avail)...))
		return body, [][2]string{{"a", "add a kit"}, {"esc", "back"}}, m.status
	}
	names := make([]string, len(m.store.Kits))
	for i, k := range m.store.Kits {
		names[i] = k.Name
	}
	body = t.Panes("Kits", names, m.cursor, "Details", m.details(), w, avail-2)
	return body, [][2]string{{"↑↓", "move"}, {"a", "add"}, {"e", "edit"}, {"d", "remove"}, {"esc", "back"}}, m.status
}

func (m Model) details() []string {
	t := m.th
	k := m.store.Kits[m.cursor]
	out := []string{" " + t.Bold(k.Name), " " + t.Dim(config.Tilde(k.ID))}
	if k.Description != "" {
		out = append(out, " "+k.Description)
	}
	out = append(out, "", " "+t.Bold("Check"))
	out = append(out, m.checkLines(k.ID)...)
	out = append(out, "", " "+t.Bold("Used by"))
	if users := m.usedBy(k.ID); len(users) > 0 {
		out = append(out, " "+strings.Join(users, ", "))
	} else {
		out = append(out, " "+t.Dim("No profile uses this kit."))
	}
	return out
}

// checkLines describe the check of kit id: ✓ verified, ◐ not verified and why, or ✕ and why.
func (m Model) checkLines(id string) []string {
	t := m.th
	r, ok := m.checks[id]
	switch {
	case !ok:
		return []string{" " + t.Dim("Checking…")}
	case r.Err != nil:
		return []string{" " + t.Err("✕ "+r.Err.Error())}
	case r.Verified:
		s := " " + t.OK("✓ verified") + t.Dim(" · local mixin")
		if r.Info.Name != "" {
			s += t.Dim(" " + r.Info.Name + " " + r.Info.Version)
		}
		return []string{s}
	default:
		return []string{" " + t.Warn("◐ not verified") + t.Dim(" · "+r.Source.String()), " " + t.Dim(r.Note)}
	}
}

func (m Model) formView(w, avail int) string {
	t := m.th
	inner := min(w-2, 76)
	title := "Add kit"
	if !m.adding {
		title = "Edit kit"
	}
	lines := append([]string{""}, m.form.View(t, inner-1)...)
	hint := "A directory, ZIP, git+https:// URL or registry reference."
	if !m.adding {
		hint = "The reference cannot change; add a new kit instead."
	}
	lines = append(lines, "", " "+t.Dim(hint))
	if m.formErr != "" {
		lines = append(lines, " "+m.formErr)
	}
	lines = append(lines, "")
	return lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, t.Frame(title, inner, nil, form.Fit(lines, avail-2)))
}
