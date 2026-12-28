// Package sbx talks to the Docker Sandboxes CLI (`sbx`).
package sbx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// Sandbox is one entry of `sbx ls --json`. Detached (cloud) sandboxes have no workspaces.
type Sandbox struct {
	Name       string    `json:"name"`
	ID         string    `json:"id"`
	Agent      string    `json:"agent"`
	Status     string    `json:"status"` // "running", "stopped", ...
	Workspaces []string  `json:"workspaces"`
	Mounts     []string  `json:"mounts"`
	CPUs       int       `json:"cpus"`
	MemoryMiB  int       `json:"memory_mib"`
	Detached   bool      `json:"detached"`
	LastUsedAt time.Time `json:"last_used_at"`
	CreatedAt  time.Time `json:"created_at"`
}

// Client is the part of sbx warden uses. Warden depends on this interface, so the UI is testable without sbx.
type Client interface {
	List(ctx context.Context) ([]Sandbox, error)
	InspectKit(ctx context.Context, ref string) (KitInfo, error)
	Inspect(ctx context.Context, name string) (Inspect, error)
	Templates(ctx context.Context) ([]Template, error)
	KitImage(ctx context.Context, ref string) (KitImage, error)
	Create(ctx context.Context, spec CreateSpec) error
	Remove(ctx context.Context, name string) error
	Run(ctx context.Context, spec RunSpec, in io.Reader, out, errw io.Writer) error
}

// Remove runs `sbx rm --force NAME`. --force skips sbx's own prompt (warden asks first) and
// stops a running sandbox before removing it. It cannot be undone.
func (Exec) Remove(ctx context.Context, name string) error {
	_, err := runLogged(ctx, cleanErr, "rm", "--force", name)
	return err
}

// CreateSpec is a sandbox to create: `sbx create --name NAME WORKLOAD PROJECT --kit MIXIN ...`.
type CreateSpec struct {
	Name     string
	Workload string
	Project  string
	Mixins   []string
}

// Args are the arguments after `sbx --no-input`.
func (c CreateSpec) Args() []string {
	a := []string{"create", "--name", c.Name, c.Workload, c.Project}
	for _, m := range c.Mixins {
		a = append(a, "--kit", m)
	}
	return a
}

// Create runs `sbx create` without a shell. It can take minutes (sbx may pull and build), so
// the caller decides when to give up by cancelling ctx.
func (Exec) Create(ctx context.Context, spec CreateSpec) error {
	_, err := runLogged(ctx, cleanErr, spec.Args()...)
	return err
}

// ErrNotInstalled means no `sbx` binary is on PATH.
var ErrNotInstalled = errors.New("sbx is not installed (not found on PATH)")

// Exec runs the real `sbx` binary.
type Exec struct{}

func (Exec) List(ctx context.Context) ([]Sandbox, error) {
	out, err := run(ctx, cleanErr, "ls", "--json")
	if err != nil {
		return nil, err
	}
	return parse(out)
}

// run runs `sbx --no-input ARGS...` without a shell and returns its stdout. --no-input: never
// prompt, so a missing login fails fast instead of hanging the UI. clean turns stderr into the error.
func run(ctx context.Context, clean func(string, error) string, args ...string) ([]byte, error) {
	return runTo(ctx, nil, clean, args...)
}

// runLogged is run that also copies the command's output to the context's log (WithLog).
func runLogged(ctx context.Context, clean func(string, error) string, args ...string) ([]byte, error) {
	return runTo(ctx, LogOf(ctx), clean, args...)
}

func runTo(ctx context.Context, log io.Writer, clean func(string, error) string, args ...string) ([]byte, error) {
	path, err := exec.LookPath("sbx")
	if err != nil {
		logCall(ctx, args, 0, ErrNotInstalled, nil, "")
		return nil, ErrNotInstalled
	}
	cmd := exec.CommandContext(ctx, path, append([]string{"--no-input"}, args...)...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if log != nil {
		_, _ = io.WriteString(log, commandLine(args))
		cmd.Stderr = io.MultiWriter(&errb, log)
		if !slices.Contains(args, "--json") {
			cmd.Stdout = io.MultiWriter(&out, log)
		}
	}
	start := time.Now()
	err = cmd.Run()
	logCall(ctx, args, time.Since(start), err, out.Bytes(), errb.String())
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("sbx %s: %w", args[0], ctx.Err())
		}
		return nil, errors.New(clean(errb.String(), err))
	}
	return out.Bytes(), nil
}

func parse(b []byte) ([]Sandbox, error) {
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, nil
	}
	var list []Sandbox
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, fmt.Errorf("unexpected `sbx ls --json` output: %w", err)
	}
	return list, nil
}

// cleanErr turns sbx's stderr ("error: not signed in to Docker\n  try: sbx login") into one line.
// sbx writes both "error:" and "Error:".
func cleanErr(stderr string, fallback error) string {
	var parts []string
	for _, l := range strings.Split(stderr, "\n") {
		l = strings.TrimSpace(l)
		if len(l) >= 6 && strings.EqualFold(l[:6], "error:") {
			l = strings.TrimSpace(l[6:])
		}
		if l != "" {
			parts = append(parts, l)
		}
	}
	if len(parts) == 0 {
		return fallback.Error()
	}
	return strings.Join(parts, " · ")
}

// Fake is a Client with canned data, for tests. Kits maps a kit reference to what InspectKit
// returns; a reference not in it does not load. Inspected maps a sandbox name to its
// `sbx inspect`, KitImages a kit reference to its online `kit inspect`, and TemplateList is
// `sbx template ls`. A name or reference that is not in a map is an error. Create appends to
// *Created when it is set and returns CreateErr; Remove does the same with Removed and
// RemoveErr, and Run with Ran and RunErr. Create and Remove write their command line and
// Output to the context's log (WithLog), as Exec does.
type Fake struct {
	Sandboxes    []Sandbox
	Err          error
	Kits         map[string]KitInfo
	Inspected    map[string]Inspect
	TemplateList []Template
	KitImages    map[string]KitImage
	Created      *[]CreateSpec
	CreateErr    error
	Removed      *[]string
	RemoveErr    error
	Ran          *[]RunSpec
	RunErr       error
	Output       string
}

func (f Fake) log(ctx context.Context, args ...string) {
	if w := LogOf(ctx); w != nil {
		_, _ = io.WriteString(w, commandLine(args)+f.Output)
	}
}

func (f Fake) Run(_ context.Context, spec RunSpec, _ io.Reader, _, _ io.Writer) error {
	if f.Ran != nil {
		*f.Ran = append(*f.Ran, spec)
	}
	return f.RunErr
}

func (f Fake) Remove(ctx context.Context, name string) error {
	f.log(ctx, "rm", "--force", name)
	if f.Removed != nil {
		*f.Removed = append(*f.Removed, name)
	}
	return f.RemoveErr
}

func (f Fake) Create(ctx context.Context, spec CreateSpec) error {
	f.log(ctx, spec.Args()...)
	if f.Created != nil {
		*f.Created = append(*f.Created, spec)
	}
	return f.CreateErr
}

func (f Fake) List(context.Context) ([]Sandbox, error) { return f.Sandboxes, f.Err }

func (f Fake) InspectKit(_ context.Context, ref string) (KitInfo, error) {
	k, ok := f.Kits[ref]
	if !ok {
		return k, errors.New("spec.yaml (or spec.yml) is required")
	}
	k.Kind = normKind(k.Kind)
	return k, nil
}

func (f Fake) Inspect(_ context.Context, name string) (Inspect, error) {
	if f.Err != nil {
		return Inspect{}, f.Err
	}
	in, ok := f.Inspected[name]
	if !ok {
		return in, fmt.Errorf("sandbox %q not found", name)
	}
	return in, nil
}

func (f Fake) Templates(context.Context) ([]Template, error) { return f.TemplateList, f.Err }

func (f Fake) KitImage(_ context.Context, ref string) (KitImage, error) {
	if f.Err != nil {
		return KitImage{}, f.Err
	}
	k, ok := f.KitImages[ref]
	if !ok {
		return k, fmt.Errorf("kit %s not found", ref)
	}
	return k, nil
}
