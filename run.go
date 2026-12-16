package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/term"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/kitsync"
	"github.com/siba-dev/warden/internal/launch"
	"github.com/siba-dev/warden/internal/sbx"
)

// runArgs are the arguments of `warden run [DIR|PROJECT] [-p PROFILE] [-- AGENT_ARGS...]`.
type runArgs struct {
	target, profile string
	agent           []string
	help            bool
}

// parseRun reads run's arguments. Flags may come before or after the target; everything
// after `--` goes to the agent unchanged.
func parseRun(args []string) (runArgs, error) {
	var r runArgs
	var targets []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			r.agent = append([]string{}, args[i+1:]...)
			i = len(args)
		case a == "-p" || a == "--profile":
			if i+1 >= len(args) {
				return r, fmt.Errorf("%s needs a profile name", a)
			}
			i++
			r.profile = args[i]
		case strings.HasPrefix(a, "--profile="):
			r.profile = strings.TrimPrefix(a, "--profile=")
		case strings.HasPrefix(a, "-p="):
			r.profile = strings.TrimPrefix(a, "-p=")
		case isHelp(a) && a != "help":
			r.help = true
		case strings.HasPrefix(a, "-") && a != "-":
			return r, fmt.Errorf("unknown flag %s for warden run", a)
		default:
			targets = append(targets, a)
		}
	}
	if len(targets) > 1 {
		return r, fmt.Errorf("warden run takes one directory or project, got %s", strings.Join(targets, " "))
	}
	if len(targets) == 1 {
		r.target = targets[0]
	}
	return r, nil
}

// exitCode is the agent's own non-zero exit status, which warden passes on without a message
// of its own (the agent or sbx has already said what happened).
type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

// run launches the sandbox for ra and attaches this terminal to its agent.
func (c cli) run(ra runArgs) error {
	store, err := config.Open()
	if err != nil {
		return err
	}
	plan, err := launch.Resolve(store, ra.target, ra.profile)
	if err != nil {
		return err
	}
	plan.Spec.AgentArgs = ra.agent
	c.header("run")
	c.result(c.t.Accented(plan.Spec.Name) + "  " + c.t.Dim(config.Tilde(plan.Dir)+" · profile "+plan.Profile.Name))

	// ctrl+c belongs to the agent while it runs, so warden catches it instead of dying first.
	// (Catching, not ignoring: an ignored signal would stay ignored in sbx too.)
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt)
	defer signal.Stop(sigs)

	o := launch.Options{Say: func(s string) { lipgloss.Println(" " + c.t.Dim(s)) }, Update: c.askUpdate}
	err = launch.Start(context.Background(), sbx.Exec{}, plan, o, os.Stdin, os.Stdout, os.Stderr)
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return exitCode(ee.ExitCode())
	}
	return err
}

// askUpdate lists what changed in an out-of-date sandbox and asks on the terminal whether to
// update (recreate) it before attaching. Without a terminal to ask on, it attaches as it is.
func (c cli) askUpdate(name string, st kitsync.Status, running bool) bool {
	lipgloss.Println()
	lipgloss.Println(" " + c.t.Warn("⟳ ") + c.t.Bold(name) + " is out of date with its profile:")
	for _, ch := range st.Changes {
		lipgloss.Println("   " + c.t.Dim("· "+config.Tilde(ch.String())))
	}
	if !term.IsTerminal(os.Stdin.Fd()) {
		lipgloss.Println(" " + c.t.Dim("Not asking without a terminal; attaching to it as it is. Update it in warden with u."))
		lipgloss.Println()
		return false
	}
	warn := "Updating removes it and creates it again: everything outside the workspace is lost."
	if running {
		warn += " It is running and will be stopped."
	}
	lipgloss.Println(" " + c.t.Warn(warn))
	lipgloss.Print(" " + c.t.Warn("? ") + "Update " + c.t.Bold(name) + " now? " + c.t.Dim("[y/N] "))
	a := strings.ToLower(strings.TrimSpace(launch.ReadLine(os.Stdin)))
	lipgloss.Println()
	return a == "y" || a == "yes"
}
