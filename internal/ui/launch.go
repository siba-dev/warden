package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"

	tea "charm.land/bubbletea/v2"

	"github.com/siba-dev/warden/internal/kitsync"
	"github.com/siba-dev/warden/internal/launch"
	"github.com/siba-dev/warden/internal/sbx"
	"github.com/siba-dev/warden/internal/theme"
)

// launchedMsg arrives when the agent of a launched sandbox exits and warden has the terminal back.
type launchedMsg struct {
	name string
	err  error
}

// launch hands the terminal to the selected project's sandbox (enter): it creates the sandbox
// from the project's profile when it does not exist yet, then attaches to its agent with
// `sbx run`. Warden comes back when the agent exits. When the sandbox is known to be out of
// date, warden first asks whether to update it; when its status is not known yet, the check
// and the question happen on the terminal before attaching.
func (m *Model) launch() tea.Cmd {
	if len(m.store.Dirs) == 0 || m.sbx == nil {
		return nil
	}
	d := m.store.Dirs[m.cursor]
	plan, err := launch.Resolve(m.store, d, "")
	if err != nil {
		m.status = m.th.Err("✕ " + err.Error())
		return nil
	}
	name := plan.Spec.Name
	if m.job != nil && m.job.name == name {
		m.status = m.th.Err("✕ wait until " + m.job.verb + " " + name + " is done")
		return nil
	}
	x, exists := m.target(d)
	s := m.syncs[d]
	known := exists && s != nil && s.name == name && s.done && !s.checking
	switch {
	case known && s.st.State == kitsync.OutOfDate:
		a := &ask{verb: "run", dir: d, old: x, newName: name}
		for _, c := range s.st.Changes {
			a.lines = append(a.lines, short(c.String()))
		}
		m.ask = a
		return nil
	case known: // in sync, or unknown (never treated as out of date): attach as it is
		return m.runPlan(plan, launch.Options{})
	}
	return m.runPlan(plan, launch.Options{Update: terminalAsk})
}

// runPlan hands the terminal to launch.Start with options o (Say is filled in).
func (m Model) runPlan(plan launch.Plan, o launch.Options) tea.Cmd {
	name := plan.Spec.Name
	run := tea.Exec
	if m.exec != nil {
		run = m.exec
	}
	return run(&launchCmd{c: m.sbx, th: m.th, plan: plan, o: o}, func(err error) tea.Msg { return launchedMsg{name, err} })
}

// confirmRun answers the "update before running?" dialog: update and run, or run as it is.
func (m Model) confirmRun(update bool) (tea.Model, tea.Cmd) {
	a := m.ask
	m.ask = nil
	plan, err := launch.Resolve(m.store, a.dir, "")
	if err != nil {
		m.status = m.th.Err("✕ " + err.Error())
		return m, nil
	}
	return m, m.runPlan(plan, launch.Options{Recreate: update})
}

func (m Model) launched(msg launchedMsg) (tea.Model, tea.Cmd) {
	var ee *exec.ExitError
	switch {
	case errors.As(msg.err, &ee):
		m.status = m.th.Warn(fmt.Sprintf("◐ %s: the agent exited with status %d", msg.name, ee.ExitCode()))
	case msg.err != nil:
		m.status = m.th.Err("✕ " + msg.name + ": " + msg.err.Error())
	default:
		m.status = m.th.OK("✓ back from " + msg.name)
	}
	m.syncAfterLoad = true
	cmd := m.refresh()
	return m, cmd
}

// launchCmd runs launch.Start on the terminal Bubble Tea releases for it.
type launchCmd struct {
	c         sbx.Client
	th        theme.Theme
	plan      launch.Plan
	o         launch.Options
	in        io.Reader
	out, errw io.Writer
}

func (l *launchCmd) SetStdin(r io.Reader)  { l.in = r }
func (l *launchCmd) SetStdout(w io.Writer) { l.out = w }
func (l *launchCmd) SetStderr(w io.Writer) { l.errw = w }

// terminalAsk marks Options.Update to be asked on the launch's terminal; launchCmd.Run
// replaces it with a function that can reach that terminal.
func terminalAsk(string, kitsync.Status, bool) bool { return false }

func (l *launchCmd) Run() error {
	con := launch.Console{T: l.th, In: l.in, Out: l.out, Ask: true}
	con.Header(l.plan)
	o := con.Options()
	o.Recreate = l.o.Recreate
	if l.o.Update == nil {
		o.Update = nil // the TUI already knew the status, and asked if it had to
	}
	return launch.Start(context.Background(), l.c, l.plan, o, l.in, l.out, l.errw)
}
