package sbx

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os/exec"
	"strings"
	"time"
)

// RunSpec is a sandbox to launch with `sbx run`, which attaches the terminal to its agent.
// When Exists is set the sandbox is attached by name (`sbx run --name NAME`); otherwise
// `sbx run` creates it first from Workload, Project and Mixins. AgentArgs go after `--`.
type RunSpec struct {
	Name      string
	Workload  string
	Project   string
	Mixins    []string
	Exists    bool
	AgentArgs []string
}

// Args are the arguments of `sbx`. There is no --no-input: sbx run is interactive.
func (r RunSpec) Args() []string {
	a := []string{"run", "--name", r.Name}
	if !r.Exists {
		a = append(a, r.Workload, r.Project)
		for _, m := range r.Mixins {
			a = append(a, "--kit", m)
		}
	}
	if len(r.AgentArgs) > 0 {
		a = append(append(a, "--"), r.AgentArgs...)
	}
	return a
}

// Run runs `sbx run` without a shell, wired to the given terminal streams, and waits until
// the agent exits. An agent that exits non-zero gives an *exec.ExitError.
func (Exec) Run(ctx context.Context, spec RunSpec, in io.Reader, out, errw io.Writer) error {
	path, err := exec.LookPath("sbx")
	if err != nil {
		return ErrNotInstalled
	}
	cmd := exec.CommandContext(ctx, path, spec.Args()...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, errw
	start := time.Now()
	err = cmd.Run()
	// stdout and stderr are the agent's session on the terminal: only the outcome is logged.
	attrs := []any{"cmd", strings.Join(spec.Args(), " "), "duration", time.Since(start).Round(time.Millisecond).String()}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			attrs = append(attrs, "exit", exit.ExitCode())
		}
		attrs = append(attrs, "error", err.Error())
	}
	slog.Info("sbx run ended", attrs...)
	return err
}

// SamePath reports whether a and b name the same directory, after resolving symlinks and,
// on Windows and macOS, ignoring case.
func SamePath(a, b string) bool { return norm(a) == norm(b) }
