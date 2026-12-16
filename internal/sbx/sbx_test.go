package sbx

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// Shape of real `sbx ls --json` output (paths anonymised); the last entry is a detached sandbox.
const sample = `[
 {"name":"claude-infra","id":"1","agent":"claude","status":"stopped","last_used_at":"2026-12-07T23:01:23.124891782Z",
  "mounts":["/home/me/infra:/home/me/infra","/home/me/skills:/home/agent/.claude/skills:ro"],
  "workspaces":["/home/me/infra"],"created_at":"2026-12-07T20:14:07Z"},
 {"name":"claude-warden","id":"2","agent":"claude","status":"running","workspaces":["/var/home/me/warden"],"created_at":"2026-12-10T22:22:24Z"},
 {"name":"kit-builder","id":"3","agent":"kit","status":"stopped","cpus":4,"memory":"8192m","memory_mib":8192,"created_at":"2026-12-07T18:39:28Z","detached":true}
]`

func TestParseRealShape(t *testing.T) {
	l, err := parse([]byte(sample))
	if err != nil || len(l) != 3 {
		t.Fatalf("parse = %v, %v", l, err)
	}
	if l[0].Workspaces[0] != "/home/me/infra" || l[1].Status != "running" || !l[2].Detached || l[2].MemoryMiB != 8192 {
		t.Errorf("fields wrong: %+v", l)
	}
	if l[0].CreatedAt.IsZero() || l[0].LastUsedAt.IsZero() {
		t.Error("timestamps not parsed")
	}
	if l, err := parse([]byte("  \n")); err != nil || l != nil {
		t.Errorf("empty output = %v, %v", l, err)
	}
	if _, err := parse([]byte("{nope")); err == nil {
		t.Error("garbage should error")
	}
}

func TestCleanErr(t *testing.T) {
	got := cleanErr("error: not signed in to Docker\n  try: sbx login\n", errors.New("exit 1"))
	if got != "not signed in to Docker · try: sbx login" {
		t.Errorf("got %q", got)
	}
	if got := cleanErr("", errors.New("exit status 1")); got != "exit status 1" {
		t.Errorf("fallback = %q", got)
	}
}

func TestGroupMatchesThroughSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	root := t.TempDir()
	real := filepath.Join(root, "var", "home", "me")
	os.MkdirAll(filepath.Join(real, "code", "proj"), 0o755)
	link := filepath.Join(root, "home") // like /home -> /var/home
	if err := os.Symlink(filepath.Join(root, "var", "home"), link); err != nil {
		t.Fatal(err)
	}
	proj := filepath.Join(link, "me", "code", "proj") // the project, reached through the symlink

	list := []Sandbox{
		{ID: "exact", Workspaces: []string{filepath.Join(real, "code", "proj")}}, // real path
		{ID: "parent", Workspaces: []string{filepath.Join(real, "code")}},        // parent dir: no
		{ID: "child", Workspaces: []string{filepath.Join(proj, "sub")}},          // inside the project: no
		{ID: "prefix", Workspaces: []string{filepath.Join(real, "code", "pro")}}, // not a path parent
		{ID: "detached", Detached: true},
	}
	if got := Group(list, []string{proj})[proj]; len(got) != 1 || got[0].ID != "exact" {
		t.Errorf("matches = %+v", got)
	}
}

// Only a sandbox's first workspace counts; later ones are extra mounts.
func TestOnlyFirstWorkspaceCounts(t *testing.T) {
	warden, kits := "/home/me/warden", "/home/me/sbx-kits"
	list := []Sandbox{
		{ID: "1", Name: "test", Status: "running", Workspaces: []string{warden, kits}},
		{ID: "2", Name: "b-stopped", Status: "stopped", Workspaces: []string{kits}},
		{ID: "3", Name: "a-running", Status: "running", Workspaces: []string{kits}},
		{ID: "4", Name: "a-stopped", Status: "stopped", Workspaces: []string{kits}},
	}
	g := Group(list, []string{warden, kits})

	if m := g[warden]; len(m) != 1 || m[0].Name != "test" {
		t.Errorf("warden = %+v", m)
	}
	var names []string
	for _, m := range g[kits] {
		names = append(names, m.Name)
	}
	// "test" mounts sbx-kits as a second workspace, so it is not listed; running first, then by name
	if want := "a-running a-stopped b-stopped"; strings.Join(names, " ") != want {
		t.Errorf("kits = %q, want %q", strings.Join(names, " "), want)
	}
}

func TestRunSpecArgs(t *testing.T) {
	create := RunSpec{Name: "dev-app", Workload: "sbx/claude", Project: "/w/app", Mixins: []string{"/k/py", "org/x:1"}, AgentArgs: []string{"--continue"}}
	if got, want := create.Args(), []string{"run", "--name", "dev-app", "sbx/claude", "/w/app", "--kit", "/k/py", "--kit", "org/x:1", "--", "--continue"}; !reflect.DeepEqual(got, want) {
		t.Errorf("create: %q", got)
	}
	attach := create
	attach.Exists, attach.AgentArgs = true, nil
	if got, want := attach.Args(), []string{"run", "--name", "dev-app"}; !reflect.DeepEqual(got, want) {
		t.Errorf("attach: %q", got)
	}
}
