// Package profiles is the profiles screen: saved combinations of an agent and kits from the
// catalog, with forms to add, edit and remove them.
package profiles

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/sbx"
	"github.com/siba-dev/warden/internal/theme"
	"github.com/siba-dev/warden/internal/ui/form"
)

// Form slots: two text fields, then the agent picker and the kit checklist.
const (
	fName = iota
	fDesc
	fAgent
	fKits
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
	agent         int             // index into sbx.Agents
	picked        map[string]bool // kit ids ticked in the form
	kitCursor     int
	missing       []string // kits of the edited profile that are not in the catalog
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
	case "a":
		m.openForm(true)
	case "enter":
		if len(m.store.Profiles) == 0 {
			m.openForm(true)
		}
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

func (m *Model) openForm(add bool) {
	m.form = form.New(m.th, "Name", "Description")
	m.form.SetPlaceholder(fName, "for example: Web dev")
	m.form.SetPlaceholder(fDesc, "optional")
	m.form.AddSlots("Agent")
	if len(m.store.Kits) > 0 {
		m.form.AddSlots("Kits")
	}
	m.adding, m.mode, m.formErr, m.agent, m.kitCursor, m.missing = add, editing, "", 0, 0, nil
	m.picked = map[string]bool{}
	if !add {
		p := m.store.Profiles[m.cursor]
		m.form.SetValue(fName, p.Name)
		m.form.SetValue(fDesc, p.Description)
		m.form.Lock(fName) // the name is the profile's key and cannot change
		m.agent = max(slices.Index(sbx.Agents, p.Agent), 0)
		for _, id := range p.Kits {
			m.picked[id] = true
		}
		m.missing = m.store.MissingKits(p)
	}
}

func (m Model) formKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	k := msg.String()
	switch {
	case k == "esc":
		m.mode = listing
		return m, nil
	case k == "enter":
		return m.submit(), nil
	case m.form.Focus() == fAgent && (k == "left" || k == "right"):
		n := len(sbx.Agents)
		if k == "left" {
			m.agent = (m.agent + n - 1) % n
		} else {
			m.agent = (m.agent + 1) % n
		}
		return m, nil
	case m.form.Focus() == fKits && len(m.store.Kits) > 0:
		switch {
		case k == "space":
			id := m.store.Kits[m.kitCursor].ID
			m.picked[id] = !m.picked[id]
			return m, nil
		case k == "up" && m.kitCursor > 0:
			m.kitCursor--
			return m, nil
		case k == "down" && m.kitCursor < len(m.store.Kits)-1:
			m.kitCursor++
			return m, nil
		}
	case m.form.Focus() >= fAgent && msg.Text != "" && k != "space":
		return m, nil // typing on the picker or checklist does nothing
	}
	var cmd tea.Cmd
	m.form, cmd = m.form.Update(msg)
	return m, cmd
}

func (m Model) submit() Model {
	p := config.Profile{Name: m.form.Value(fName), Description: m.form.Value(fDesc), Agent: sbx.Agents[m.agent]}
	for _, k := range m.store.Kits {
		if m.picked[k.ID] {
			p.Kits = append(p.Kits, k.ID)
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

// View returns the body, avail rows tall and w cells wide, the key help and a status.
func (m Model) View(w, avail int) (body string, keys [][2]string, status string) {
	t := m.th
	switch {
	case m.mode == editing:
		keys := [][2]string{{"tab", "next"}, {"enter", "save"}, {"esc", "cancel"}}
		switch m.form.Focus() {
		case fAgent:
			keys = append([][2]string{{"←→", "agent"}}, keys...)
		case fKits:
			keys = append([][2]string{{"space", "toggle"}}, keys...)
		}
		return m.formView(w, avail), keys, ""
	case m.mode == confirming:
		p := m.store.Profiles[m.cursor]
		body = lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, t.Frame("Remove profile?", min(w-2, 56), nil, form.Fit([]string{
			"", " " + p.Name, " " + t.Dim("Its kits stay in the catalog."), "",
			" " + t.Choice("y", "Remove", m.confirmRemove, t.Danger) + "   " + t.Choice("n", "Keep", !m.confirmRemove, t.Accent), ""}, avail-2)))
		return body, [][2]string{{"←→", "choose"}, {"enter", "confirm"}, {"y/n", "remove/keep"}}, ""
	case len(m.store.Profiles) == 0:
		return m.emptyView(w, avail)
	}
	names := make([]string, len(m.store.Profiles))
	for i, p := range m.store.Profiles {
		names[i] = p.Name
	}
	body = t.Panes("Profiles", names, m.cursor, "Details", m.details(), w, avail-2)
	return body, [][2]string{{"↑↓", "move"}, {"a", "add"}, {"e", "edit"}, {"d", "remove"}, {"k", "kits"}, {"esc", "back"}}, m.status
}

func (m Model) emptyView(w, avail int) (string, [][2]string, string) {
	t := m.th
	lines := []string{t.Bold("No profiles yet"), "", t.Dim("A profile is an agent plus the kits it starts with."), ""}
	keys := [][2]string{{"a", "add a profile"}, {"k", "kits"}, {"esc", "back"}}
	if len(m.store.Kits) == 0 {
		lines = append(lines, t.Warn("Add a kit first: ")+t.Dim("press ")+t.Button(" k ")+t.Dim(" to open the kit catalog"),
			t.Dim("or press a for a profile with an agent only"))
		keys = [][2]string{{"k", "add a kit"}, {"a", "agent-only profile"}, {"esc", "back"}}
	} else {
		lines = append(lines, t.Dim("Press ")+t.Button(" a ")+t.Dim(" to create your first profile"))
	}
	body := lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, lipgloss.JoinVertical(lipgloss.Center, form.Fit(lines, avail)...))
	return body, keys, m.status
}

func (m Model) details() []string {
	t := m.th
	p := m.store.Profiles[m.cursor]
	out := []string{" " + t.Bold(p.Name)}
	if p.Description != "" {
		out = append(out, " "+t.Dim(p.Description))
	}
	out = append(out, "", " "+t.Bold("Agent"), " "+p.Agent, "", " "+t.Bold("Kits"))
	if len(p.Kits) == 0 {
		out = append(out, " "+t.Dim("None: the agent only."))
	}
	for _, id := range p.Kits {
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

	agent := sbx.Agents[m.agent]
	if f.Focus() == fAgent {
		agent = t.Accented("← ") + t.Bold(agent) + t.Accented(" →")
	} else {
		agent = "  " + agent
	}
	lines = append(lines, f.Line(t, "Agent", f.Focus() == fAgent, agent))

	// The checklist gets the rows the rest of the form leaves, scrolled to keep its cursor visible.
	tail := m.tailLines()
	rows := max(avail-2-len(lines)-len(tail), 1)
	pad := strings.Repeat(" ", f.LabelWidth())
	if len(m.store.Kits) == 0 {
		lines = append(lines, f.Line(t, "Kits", f.Focus() == fKits, t.Dim("The catalog is empty. Add kits with k on the profiles list.")))
	}
	start := max(0, min(m.kitCursor-rows+1, len(m.store.Kits)-rows))
	for i := start; i < len(m.store.Kits) && i < start+rows; i++ {
		k := m.store.Kits[i]
		box := t.Dim("○")
		if m.picked[k.ID] {
			box = t.OK("●")
		}
		name := k.Name
		if f.Focus() == fKits && i == m.kitCursor {
			name = t.Accented(name)
		}
		if i == start {
			lines = append(lines, f.Line(t, "Kits", f.Focus() == fKits, box+" "+name))
		} else {
			lines = append(lines, pad+box+" "+name)
		}
	}
	lines = append(lines, tail...)
	return lipgloss.Place(w, avail, lipgloss.Center, lipgloss.Center, t.Frame(title, inner, nil, form.Fit(lines, avail-2)))
}

// tailLines are the form's lines below the checklist: warnings, the error and a margin.
func (m Model) tailLines() []string {
	t := m.th
	var out []string
	if len(m.missing) > 0 {
		out = append(out, "", " "+t.Warn("◐ not in the kit catalog, dropped on save: ")+t.Dim(strings.Join(m.missing, ", ")))
	}
	if !m.adding {
		out = append(out, "", " "+t.Dim("The name cannot change. To rename, add a new profile."))
	}
	if m.formErr != "" {
		out = append(out, " "+m.formErr)
	}
	return append(out, "")
}
