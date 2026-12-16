package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"

	tea "charm.land/bubbletea/v2"

	"github.com/siba-dev/warden/internal/launch"
	"github.com/siba-dev/warden/internal/sbx"
)

// launchedMsg arrives when the agent of a launched sandbox exits and warden has the terminal back.
type launchedMsg struct {
	name string
	err  error
}

// launch hands the terminal to the selected project's sandbox (enter): it creates the sandbox
// from the project's profile when it does not exist yet, then attaches to its agent with
// `sbx run`. Warden comes back when the agent exits.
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
	if m.job != nil && m.job.name == plan.Spec.Name {
		m.status = m.th.Err("✕ wait until " + m.job.verb + " " + plan.Spec.Name + " is done")
		return nil
	}
	name := plan.Spec.Name
	return tea.Exec(&launchCmd{c: m.sbx, plan: plan}, func(err error) tea.Msg { return launchedMsg{name, err} })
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
	plan      launch.Plan
	in        io.Reader
	out, errw io.Writer
}

func (l *launchCmd) SetStdin(r io.Reader)  { l.in = r }
func (l *launchCmd) SetStdout(w io.Writer) { l.out = w }
func (l *launchCmd) SetStderr(w io.Writer) { l.errw = w }

func (l *launchCmd) Run() error {
	say := func(s string) { fmt.Fprintln(l.out, "warden: "+s) }
	return launch.Start(context.Background(), l.c, l.plan, say, l.in, l.out, l.errw)
}
