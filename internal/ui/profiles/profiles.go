// Package profiles is the profiles screen: saved combinations of one workload kit and any
// mixins from the catalog, with forms to add, edit and remove them.
package profiles

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/theme"
	"github.com/siba-dev/warden/internal/ui/form"
)

// Form slots: two text fields, then the workload picker and the mixin checklist.
const (
	fName = iota
	fDesc
	fWorkload
	fMixins
)

type mode int

const (
	listing mode = iota
	editing
	confirming
)

type Model struct {
	store         *config.Store
	th            theme.Theme
	cursor        int
	mode          mode
	form          form.Model
	adding        bool
	workload      int             // index into workloads()
	picked        map[string]bool // mixin ids ticked in the form
	kitCursor     int             // index into mixins()
	missing       []string        // kits of the edited profile that are not in the catalog
	formErr       string
	confirmRemove bool
	status        string
	next          string
}

func New(s *config.Store, t theme.Theme) Model { return Model{store: s, th: t} }

// Next is where the user asked to go: "" to stay, "home" to leave, "kits" for the kit catalog.
func (m Model) Next() string { return m.next }

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		m.th = theme.New(msg.IsDark())
		m.form.SetTheme(m.th)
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
	case "k":
		m.next = "kits"
	case "up":
		m.cursor = max(m.cursor-1, 0)
	case "down":
		m.cursor = max(min(m.cursor+1, len(m.store.Profiles)-1), 0)
	case "a", "enter":
		if msg.String() == "enter" && len(m.store.Profiles) > 0 {
			break
		}
		if len(m.workloads()) == 0 {
			m.status = m.th.Warn("◐ add a workload kit first: press k")
			break
		}
		m.openForm(true)
	case "e":
		if len(m.store.Profiles) > 0 {
			m.openForm(false)
		}
	case "d":
		if len(m.store.Profiles) > 0 {
			m.mode, m.confirmRemove = confirming, false
		}
	}
	return m, nil
}

func (m *Model) remove() {
	p := m.store.Profiles[m.cursor]
	if err := m.store.RemoveProfile(p.Name); err != nil {
		m.status = m.th.Err("✕ " + err.Error())
	} else {
		m.status = m.th.Notice("removed " + p.Name)
	}
	m.cursor = max(min(m.cursor, len(m.store.Profiles)-1), 0)
	m.mode = listing
}

// workloads and mixins are the catalog's kits of each kind, in catalog order.
func (m Model) workloads() []config.Kit { return m.ofKind(config.KindWorkload) }
func (m Model) mixins() []config.Kit    { return m.ofKind(config.KindMixin) }

func (m Model) ofKind(kind string) []config.Kit {
	var out []config.Kit
	for _, k := range m.store.Kits {
		if k.Kind == kind {
			out = append(out, k)
		}
	}
	return out
}

func (m *Model) openForm(add bool) {
	m.form = form.New(m.th, "Name", "Description")
	m.form.SetPlaceholder(fName, "for example: Web dev")
	m.form.SetPlaceholder(fDesc, "optional")
	m.form.AddSlots("Workload")
	if len(m.mixins()) > 0 {
		m.form.AddSlots("Mixins")
	}
	m.adding, m.mode, m.formErr, m.workload, m.kitCursor, m.missing = add, editing, "", 0, 0, nil
	m.picked = map[string]bool{}
	if !add {
		p := m.store.Profiles[m.cursor]
		m.form.SetValue(fName, p.Name)
		m.form.SetValue(fDesc, p.Description)
		m.form.Lock(fName) // the name is the profile's key and cannot change
		m.workload = max(slices.IndexFunc(m.workloads(), func(k config.Kit) bool { return k.ID == p.Workload }), 0)
		for _, id := range p.Mixins {
			m.picked[id] = true
		}
		m.missing = m.store.MissingKits(p)
	}
}

func (m Model) formKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	k := msg.String()
	mixins := m.mixins()
	switch {
	case k == "esc":
		m.mode = listing
		return m, nil
	case k == "enter":
		return m.submit(), nil
	case m.form.Focus() == fWorkload && (k == "left" || k == "right"):
		if n := len(m.workloads()); n > 0 {
			if k == "left" {
				m.workload = (m.workload + n - 1) % n
			} else {
				m.workload = (m.workload + 1) % n
			}
		}
		return m, nil
	case m.form.Focus() == fMixins && len(mixins) > 0:
		switch {
		case k == "space":
			id := mixins[m.kitCursor].ID
			m.picked[id] = !m.picked[id]
			return m, nil
		case k == "up" && m.kitCursor > 0:
			m.kitCursor--
			return m, nil
		case k == "down" && m.kitCursor < len(mixins)-1:
			m.kitCursor++
			return m, nil
		}
	}
	if m.form.Focus() >= fWorkload && msg.Text != "" {
		return m, nil // typing on the picker or checklist does nothing
	}
	var cmd tea.Cmd
	m.form, cmd = m.form.Update(msg)
	return m, cmd
}

func (m Model) submit() Model {
	p := config.Profile{Name: m.form.Value(fName), Description: m.form.Value(fDesc)}
	if w := m.workloads(); len(w) > 0 {
		p.Workload = w[m.workload].ID
	}
	for _, k := range m.mixins() {
		if m.picked[k.ID] {
			p.Mixins = append(p.Mixins, k.ID)
		}
	}
	var err error
	if m.adding {
		err = m.store.AddProfile(p)
	} else {
		err = m.store.UpdateProfile(p)
	}
	if err != nil {
		m.formErr = m.th.Err("✕ " + err.Error())
		return m
	}
	if m.adding {
		m.cursor = len(m.store.Profiles) - 1
		m.status = m.th.OK("✓ added " + p.Name)
	} else {
		m.status = m.th.OK("✓ saved " + p.Name)
	}
	m.mode = listing
	return m
}

// Typing reports whether a text field has the keys, so letters such as q are typed, not commands.
func (m Model) Typing() bool { return m.mode == editing }

// View returns the body, avail rows tall and w cells wide, the key help (the keys that switch
// screens in right) and a status.
func (m Model) View(w, avail int) (body string, keys, right [][2]string, status string) {
	t := m.th
	switch {
	case m.mode == editing:
		keys := [][2]string{{"tab", "next"}, {"enter", "save"}, {"esc", "cancel"}}
		switch m.form.Focus() {
		case fWorkload:
			keys = append([][2]string{{"←→", "workload"}}, keys...)
		case fMixins:
			keys = append([][2]string{{"space", "toggle"}}, keys...)
		}
		return m.formView(w, avail), keys, nil, ""
	case m.mode == confirming:
		p := m.store.Profiles[m.cursor]
		body = lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, t.Frame("Remove profile?", min(w-2, 56), nil, form.Fit([]string{
			"", " " + p.Name, " " + t.Dim("Its kits stay in the catalog."), "",
			" " + t.Choice("y", "Remove", m.confirmRemove, t.Danger) + "   " + t.Choice("n", "Keep", !m.confirmRemove, t.Accent), ""}, avail-2)))
		return body, [][2]string{{"←→", "choose"}, {"enter", "confirm"}, {"y/n", "remove/keep"}}, nil, ""
	case len(m.store.Profiles) == 0:
		return m.emptyView(w, avail)
	}
	names := make([]string, len(m.store.Profiles))
	for i, p := range m.store.Profiles {
		names[i] = p.Name
	}
	body = t.Panes("Profiles", names, m.cursor, "Details", m.details(theme.DetailsWidth(w)), w, avail-2)
	return body, [][2]string{{"↑↓", "move"}, {"a", "add"}, {"e", "edit"}, {"d", "remove"}, {"esc", "back"}}, [][2]string{{"k", "kits"}}, m.status
}

func (m Model) emptyView(w, avail int) (string, [][2]string, [][2]string, string) {
	t := m.th
	lines := []string{t.Bold("No profiles yet"), "", t.Dim("A profile is one workload kit (the agent) plus any mixins."), ""}
	keys := [][2]string{{"a", "add a profile"}, {"esc", "back"}}
	if len(m.workloads()) == 0 {
		lines = append(lines, t.Warn("Add a workload kit first: ")+t.Dim("press ")+t.Button(" k ")+t.Dim(" to open the kit catalog"),
			t.Dim("for example sbx/claude, as type workload"))
		keys = [][2]string{{"esc", "back"}}
	} else {
		lines = append(lines, t.Dim("Press ")+t.Button(" a ")+t.Dim(" to create your first profile"))
	}
	body := lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, lipgloss.JoinVertical(lipgloss.Center, form.Fit(lines, avail)...))
	return body, keys, [][2]string{{"k", "kits"}}, m.status
}

func (m Model) details(w int) []string {
	t := m.th
	p := m.store.Profiles[m.cursor]
	out := []string{" " + t.Bold(p.Name)}
	if p.Description != "" {
		out = append(out, theme.Wrap(t.Dim(p.Description), w)...)
	}
	out = append(out, "", " "+t.Bold("Workload"))
	switch k, ok := m.store.Kit(p.Workload); {
	case p.Workload == "":
		out = append(out, " "+t.Warn("◐ no workload kit: edit to choose one"))
	case !ok:
		out = append(out, " "+t.Warn("◐ "+config.Tilde(p.Workload)+" is not in the kit catalog"))
	default:
		out = append(out, " "+k.Name+" "+t.Dim(config.Tilde(k.ID)))
	}
	out = append(out, "", " "+t.Bold("Mixins"))
	if len(p.Mixins) == 0 {
		out = append(out, " "+t.Dim("None."))
	}
	for _, id := range p.Mixins {
		if k, ok := m.store.Kit(id); ok {
			out = append(out, " "+t.OK("●")+" "+k.Name+" "+t.Dim(config.Tilde(k.ID)))
		} else {
			out = append(out, " "+t.Warn("◐ "+config.Tilde(id)+" is not in the kit catalog"))
		}
	}
	return out
}

func (m Model) formView(w, avail int) string {
	t := m.th
	inner := min(w-2, 76)
	title := "Add profile"
	if !m.adding {
		title = "Edit profile"
	}
	f := m.form
	lines := append([]string{""}, f.View(t, inner-1)...)

	workload := t.Dim("none in the catalog: add one with k")
	if ws := m.workloads(); len(ws) > 0 {
		name := ws[m.workload].Name
		if f.Focus() == fWorkload {
			workload = t.Accented("← ") + t.Bold(name) + t.Accented(" →")
		} else {
			workload = "  " + name
		}
	}
	lines = append(lines, f.Line(t, "Workload", f.Focus() == fWorkload, workload))

	// The checklist gets the rows the rest of the form leaves, scrolled to keep its cursor visible.
	mixins := m.mixins()
	tail := m.tailLines(inner)
	rows := max(avail-2-len(lines)-len(tail), 1)
	pad := strings.Repeat(" ", f.LabelWidth())
	if len(mixins) == 0 {
		lines = append(lines, f.Line(t, "Mixins", false, t.Dim("No mixins in the catalog.")))
	}
	start := max(0, min(m.kitCursor-rows+1, len(mixins)-rows))
	for i := start; i < len(mixins) && i < start+rows; i++ {
		k := mixins[i]
		box := t.Dim("○")
		if m.picked[k.ID] {
			box = t.OK("●")
		}
		name := k.Name
		if f.Focus() == fMixins && i == m.kitCursor {
			name = t.Accented(name)
		}
		if i == start {
			lines = append(lines, f.Line(t, "Mixins", f.Focus() == fMixins, box+" "+name))
		} else {
			lines = append(lines, pad+box+" "+name)
		}
	}
	lines = append(lines, tail...)
	return lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, t.Frame(title, inner, nil, form.Fit(lines, avail-2)))
}

// tailLines are the form's lines below the checklist: warnings, the error and a margin.
func (m Model) tailLines(inner int) []string {
	t := m.th
	var out []string
	if len(m.missing) > 0 {
		out = append(out, "", " "+t.Warn("◐ not in the kit catalog, replaced or dropped on save: ")+t.Dim(strings.Join(m.missing, ", ")))
	}
	if !m.adding {
		out = append(out, "", " "+t.Dim("The name cannot change. To rename, add a new profile."))
	}
	if m.formErr != "" {
		out = append(out, theme.Wrap(m.formErr, inner-1)...)
	}
	return append(out, "")
}
