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
	fKind // a slot after the text fields: the workload/mixin selector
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

// fetchedMsg carries a FetchKit result for the form.
type fetchedMsg struct {
	seq int
	r   sbx.KitCheck
}

type Model struct {
	store         *config.Store
	sbx           sbx.Client
	th            theme.Theme
	cursor        int
	mode          mode
	form          form.Model
	adding        bool   // the form adds a kit (otherwise it edits the selected one)
	kind          string // the kind chosen in the form
	checking      int    // seq of the submit being checked, 0 if none
	fetching      int    // seq of the fetch running, 0 if none
	fetchedRef    string // the reference last fetched in the add form
	kindTouched   bool   // the user chose the type in the add form, so a fetch leaves it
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

// Next is where the user asked to go: "" to stay, "home" to leave, "profiles" for the profiles screen.
func (m Model) Next() string { return m.next }

// Init checks every kit in the background, so the details show whether each still loads
// and is still of its kind. A kit without a valid kind (a hand-edited file) is not checked.
func (m Model) Init() tea.Cmd {
	var cmds []tea.Cmd
	for _, k := range m.store.Kits {
		if validKind(k.Kind) {
			cmds = append(cmds, m.check(k.ID, k.Kind, 0))
		}
	}
	return tea.Batch(cmds...)
}

func validKind(k string) bool { return k == config.KindWorkload || k == config.KindMixin }

func (m Model) check(ref, kind string, seq int) tea.Cmd {
	c := m.sbx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute) // a v3 kit may be built
		defer cancel()
		return checkedMsg{seq, ref, sbx.CheckKit(ctx, c, ref, kind)}
	}
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		m.th = theme.New(msg.IsDark())
		m.form.SetTheme(m.th)
	case checkedMsg:
		return m.checked(msg), nil
	case fetchedMsg:
		return m.fetched(msg), nil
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
	k := config.Kit{ID: msg.r.ID, Kind: m.kind, Name: m.form.Value(fName), Description: m.form.Value(fDesc)}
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
	case "p":
		m.next = "profiles"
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
	case "f":
		if len(m.store.Kits) > 0 {
			m.openForm(false)
			return m.fetchKit(m.store.Kits[m.cursor].ID)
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
	m.adding, m.mode, m.formErr, m.checking, m.fetching, m.kind = add, editing, "", 0, 0, config.KindMixin
	m.fetchedRef, m.kindTouched = "", false
	if add {
		m.form.AddSlots("Type")
	} else {
		k := m.store.Kits[m.cursor]
		m.form.SetValue(fRef, config.Tilde(k.ID))
		m.form.SetValue(fName, k.Name)
		m.form.SetValue(fDesc, k.Description)
		m.form.Lock(fRef) // the id is the kit's key and cannot change, and neither can the kind
		m.kind = k.Kind
	}
}

func (m Model) formKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode, m.checking, m.fetching = listing, 0, 0
		return m, nil
	case "enter":
		return m.submit()
	case "left", "right":
		if m.adding && m.form.Focus() == fKind {
			m.kindTouched = true
			if m.kind == config.KindMixin {
				m.kind = config.KindWorkload
			} else {
				m.kind = config.KindMixin
			}
			return m, nil
		}
	}
	if m.form.Focus() == fKind && msg.Text != "" {
		return m, nil // typing on the selector does nothing
	}
	was := m.form.Focus()
	var cmd tea.Cmd
	m.form, cmd = m.form.Update(msg)
	if m.adding && was == fRef && m.form.Focus() != fRef {
		if ref := m.form.Value(fRef); ref != "" && ref != m.fetchedRef {
			m.fetchedRef = ref
			var fetch tea.Cmd
			m, fetch = m.fetchKit(ref)
			return m, tea.Batch(cmd, fetch)
		}
	}
	return m, cmd
}

// fetchKit starts fetching kit ref with `sbx kit inspect`, to fill in the form's name,
// description and (when adding) type. The add form fetches when focus leaves the reference;
// f on the list opens the edit form and fetches.
func (m Model) fetchKit(ref string) (Model, tea.Cmd) {
	if m.checking != 0 {
		return m, nil
	}
	if _, _, err := sbx.NormalizeKit(ref); err != nil {
		m.formErr = m.th.Err("✕ " + err.Error())
		return m, nil
	}
	m.seq++
	m.fetching, m.formErr = m.seq, m.th.Warn("◐ Fetching from the kit…")
	c, seq := m.sbx, m.seq
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute) // a v3 kit may be built
		defer cancel()
		return fetchedMsg{seq, sbx.FetchKit(ctx, c, ref)}
	}
}

// fetched fills the form from what the kit reports. When adding, it fills only empty fields
// (the fetch was not asked for) and the type unless the user chose one; a kit's type cannot
// change, so editing takes name and description only, replacing them (f asked for it).
// A value the kit does not report leaves the field as it is.
func (m Model) fetched(msg fetchedMsg) Model {
	if msg.seq != m.fetching || m.mode != editing {
		return m // the form was closed since
	}
	m.fetching = 0
	t, r := m.th, msg.r
	switch {
	case r.Err != nil:
		m.formErr = t.Err("✕ " + r.Err.Error())
		return m
	case r.Note != "":
		m.formErr = t.Warn("◐ cannot fetch from the kit: " + r.Note)
		return m
	}
	var got []string
	set := func(field int, v, label string) {
		if v != "" && (!m.adding || m.form.Value(field) == "") {
			m.form.SetValue(field, v)
			got = append(got, label)
		}
	}
	set(fName, r.Info.Title(), "name")
	set(fDesc, r.Info.Description, "description")
	kindOK := validKind(r.Info.Kind)
	if kindOK && m.adding && !m.kindTouched {
		m.kind = r.Info.Kind
		got = append(got, "type")
	}
	switch {
	case !m.adding && kindOK && r.Info.Kind != m.kind:
		m.formErr = t.Warn("◐ the kit is now a " + r.Info.Kind + "; add it again to change its type")
	case len(got) == 0 && m.adding:
		m.formErr = ""
	case len(got) == 0:
		m.formErr = t.Warn("◐ the kit reports no name or description")
	default:
		m.formErr = t.OK("✓ fetched " + strings.Join(got, ", ") + " from the kit")
	}
	return m
}

func (m Model) submit() (Model, tea.Cmd) {
	if m.checking != 0 || m.fetching != 0 {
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
	cmd := m.check(id, m.kind, m.seq)
	return m, cmd
}

// usedBy names the profiles that use kit id, with the role it has there.
func (m Model) usedBy(id string) []string {
	var out []string
	for _, p := range m.store.Profiles {
		switch {
		case p.Workload == id:
			out = append(out, p.Name+" (workload)")
		case slices.Contains(p.Mixins, id):
			out = append(out, p.Name+" (mixin)")
		}
	}
	return out
}

// Typing reports whether a text field has the keys, so letters such as q are typed, not commands.
func (m Model) Typing() bool { return m.mode == editing }

// View returns the body, avail rows tall and w cells wide, the key help (the keys that switch
// screens in right) and a status.
func (m Model) View(w, avail int) (body string, keys, right [][2]string, status string) {
	t := m.th
	switch {
	case m.mode == editing:
		keys := [][2]string{{"tab", "next field"}, {"enter", "save"}, {"esc", "cancel"}}
		if m.adding && m.form.Focus() == fKind {
			keys = append([][2]string{{"←→", "type"}}, keys...)
		}
		return m.formView(w, avail), keys, nil, ""
	case m.mode == confirming:
		k := m.store.Kits[m.cursor]
		body = lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, t.Frame("Remove kit?", min(w-2, 56), nil, form.Fit([]string{
			"", " " + k.Name, " " + t.Dim(config.Tilde(k.ID)), " " + t.Dim("The kit itself is not touched."), "",
			" " + t.Choice("y", "Remove", m.confirmRemove, t.Danger) + "   " + t.Choice("n", "Keep", !m.confirmRemove, t.Accent), ""}, avail-2)))
		return body, [][2]string{{"←→", "choose"}, {"enter", "confirm"}, {"y/n", "remove/keep"}}, nil, ""
	case len(m.store.Kits) == 0:
		body = lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, lipgloss.JoinVertical(lipgloss.Center, form.Fit([]string{
			t.Bold("No kits yet"), "",
			t.Dim("A workload kit is the agent, such as sbx/claude."),
			t.Dim("A mixin adds tools, settings or network access to it."),
			t.Dim("Profiles pick one workload and any mixins from this catalog."), "",
			t.Dim("Press ") + t.Button(" a ") + t.Dim(" to add your first kit")}, avail)...))
		return body, [][2]string{{"a", "add a kit"}, {"esc", "back"}}, [][2]string{{"p", "profiles"}}, m.status
	}
	names := make([]string, len(m.store.Kits))
	for i, k := range m.store.Kits {
		names[i] = k.Name + " · " + kindLabel(k.Kind)
	}
	body = t.Panes("Kits", names, m.cursor, "Details", m.details(theme.DetailsWidth(w)), w, avail-2)
	return body, [][2]string{{"↑↓", "move"}, {"a", "add"}, {"e", "edit"}, {"f", "fetch info"}, {"d", "remove"}, {"esc", "back"}}, [][2]string{{"p", "profiles"}}, m.status
}

func (m Model) details(w int) []string {
	t := m.th
	k := m.store.Kits[m.cursor]
	out := []string{" " + t.Bold(k.Name), " " + t.Dim(config.Tilde(k.ID))}
	if k.Description != "" {
		out = append(out, theme.Wrap(k.Description, w)...)
	}
	out = append(out, "", " "+t.Bold("Type"))
	if validKind(k.Kind) {
		out = append(out, " "+k.Kind)
	} else {
		out = append(out, " "+t.Warn("◐ no valid type"))
	}
	out = append(out, "", " "+t.Bold("Check"))
	if validKind(k.Kind) {
		out = append(out, m.checkLines(k.ID, w)...)
	} else {
		out = append(out, " "+t.Dim("Not checked. Remove it and add it again."))
	}
	out = append(out, "", " "+t.Bold("Used by"))
	if users := m.usedBy(k.ID); len(users) > 0 {
		out = append(out, " "+strings.Join(users, ", "))
	} else {
		out = append(out, " "+t.Dim("No profile uses this kit."))
	}
	return out
}

// checkLines describe the check of kit id: ✓ verified, ◐ not verified and why, or ✕ and why.
func (m Model) checkLines(id string, w int) []string {
	t := m.th
	r, ok := m.checks[id]
	switch {
	case !ok:
		return []string{" " + t.Dim("Checking…")}
	case r.Err != nil:
		return theme.Wrap(t.Err("✕ "+r.Err.Error()), w)
	case r.Verified:
		s := " " + t.OK("✓ verified") + t.Dim(" · "+r.Source.String()+" "+r.Info.Kind)
		if r.Info.Name != "" {
			s += t.Dim(" " + r.Info.Name + " " + r.Info.Version)
		}
		return []string{s}
	default:
		return append([]string{" " + t.Warn("◐ not verified") + t.Dim(" · "+r.Source.String())}, theme.Wrap(t.Dim(r.Note), w)...)
	}
}

func (m Model) formView(w, avail int) string {
	t := m.th
	inner := min(w-2, 76)
	title := "Add kit"
	if !m.adding {
		title = "Edit kit"
	}
	f := m.form
	lines := append([]string{""}, f.View(t, inner-1)...)
	kind := t.Dim(kindLabel(m.kind))
	if m.adding {
		kind = "  " + m.kind
		if f.Focus() == fKind {
			kind = t.Accented("← ") + t.Bold(m.kind) + t.Accented(" →")
		}
	}
	lines = append(lines, f.Line(t, "Type", m.adding && f.Focus() == fKind, kind))
	hint := []string{"Path, ZIP, git+https:// URL or registry ref (sbx/claude).",
		"Name, description and type are fetched from the kit."}
	if !m.adding {
		hint = []string{"Reference and type cannot change; add a new kit instead.",
			"f on the kit list fetches name and description from the kit."}
	}
	lines = append(lines, "", " "+t.Dim(hint[0]), " "+t.Dim(hint[1]))
	if m.formErr != "" {
		lines = append(lines, theme.Wrap(m.formErr, inner-1)...)
	}
	lines = append(lines, "")
	return lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, t.Frame(title, inner, nil, form.Fit(lines, avail-2)))
}

// kindLabel is a kit's kind for display; an invalid one (hand-edited file) shows as "no type".
func kindLabel(k string) string {
	if validKind(k) {
		return k
	}
	return "no type"
}
