// Package sbx talks to the Docker Sandboxes CLI (`sbx`).
package sbx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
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
}

// ErrNotInstalled means no `sbx` binary is on PATH.
var ErrNotInstalled = errors.New("sbx is not installed (not found on PATH)")

// Exec runs the real `sbx` binary.
type Exec struct{}

func (Exec) List(ctx context.Context) ([]Sandbox, error) {
	path, err := exec.LookPath("sbx")
	if err != nil {
		return nil, ErrNotInstalled
	}
	// --no-input: never prompt, so a missing login fails fast instead of hanging the UI.
	cmd := exec.CommandContext(ctx, path, "--no-input", "ls", "--json")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("sbx ls: %w", ctx.Err())
		}
		return nil, errors.New(cleanErr(errb.String(), err))
	}
	return parse(out.Bytes())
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

// Fake is a Client with canned data, for tests. Kits maps a local kit path to what inspecting it
// returns; a path not in it does not load.
type Fake struct {
	Sandboxes []Sandbox
	Err       error
	Kits      map[string]KitInfo
}

func (f Fake) List(context.Context) ([]Sandbox, error) { return f.Sandboxes, f.Err }

func (f Fake) InspectKit(_ context.Context, ref string) (KitInfo, error) {
	k, ok := f.Kits[ref]
	switch {
	case !ok:
		return k, errors.New("spec.yaml (or spec.yml) is required")
	case k.Kind != "mixin":
		return k, ErrNotMixin
	}
	return k, nil
}
