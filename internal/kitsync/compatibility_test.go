package kitsync

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/sbx"
)

// The kits are pinned to exact content, so that only another sbx or another warden changes the
// result: Docker Hub tags move, version tags such as sbx/shell:1.1.0 too. Of both registry kits
// there are two versions, so a profile can name another one than the sandbox was created from.
// To warden that is the same kit with other content, as when a tag moves.
const (
	shell        = "sbx/shell@sha256:3dbfeb4ac5f4de852490d94466014fb4cfe4fe4933457a70c8ebb83d6b32e839"      // 1.1.0
	shellOther   = "sbx/shell@sha256:897303c25b0eef2a4464a99efccb1d65bb3083d7180041c045aadeaa5022f0b2"      // 1.0.0
	githubSSH    = "sbx/github-ssh@sha256:0f427f631f8f4c33b0756028c118581d8d6745817b078414f86444ac6f6f91f4" // 1.2.0
	githubSSHNew = "sbx/github-ssh@sha256:771a69933fee8fb2cf34df4ce38bff2997cbaaa9a58835f394d6d14c3989e2a2" // 1.2.1
	gitKit       = "git+https://github.com/docker/sandbox-kit-spec.git#ref=a09a310bee80ce8d680437a04e5c0f0c889403f6&dir=examples/motd"
	busybox      = "busybox@sha256:5b0da975d434fb4475a57a353c505122dffbe8b066b7414a3a4391e20bc41028" // 1.37, for the local kit
)

// TestSbxCompatibility is what the sbx compatibility pipeline runs (.github/workflows/sbx-compatibility.yml),
// for one sbx version at a time. It runs warden's commands against the real sbx, checks what warden makes
// of the answers, and saves the answers of every sync check, for tests that need no sbx.
//
// It needs a working sbx (KVM on Linux, signed in, git kits from github.com/docker/ allowed) and
// an SSH agent, with or without keys (for sbx/github-ssh). It takes minutes and pulls from Docker
// Hub, so it is skipped unless WARDEN_SBX_COMPATIBILITY names the directory to save to. To run it
// yourself (it creates and removes two sandboxes):
//
//	WARDEN_SBX_COMPATIBILITY=/tmp/sbx-outputs go test -run TestSbxCompatibility -v -timeout 30m ./internal/kitsync
func TestSbxCompatibility(t *testing.T) {
	save := os.Getenv("WARDEN_SBX_COMPATIBILITY")
	if save == "" {
		t.Skip("set WARDEN_SBX_COMPATIBILITY to a directory to run against the real sbx (creates and removes two sandboxes)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	// A fixed path and fixed sandbox names (below): both end up in the saved answers.
	root := filepath.Join(os.TempDir(), "warden-compat")
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	project := filepath.Join(root, "project")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	local := filepath.Join(root, "warden-compat-local")
	writeKit(t, local, "Warden compat local", "local one")

	out := &outputs{dir: save, kits: map[string][]byte{}}
	t.Run("kits", func(t *testing.T) { testKits(sbx.WithLog(ctx, testLog{t}), t, local) })
	t.Run("errors", func(t *testing.T) { testErrors(sbx.WithLog(ctx, testLog{t}), t, root) })
	t.Run("workload only", func(t *testing.T) { testWorkloadOnly(sbx.WithLog(ctx, testLog{t}), t, out, project) })
	t.Run("mixins", func(t *testing.T) { testMixins(sbx.WithLog(ctx, testLog{t}), t, out, project, local) })
}

// testKits inspects a kit from every source, as the catalog does.
func testKits(ctx context.Context, t *testing.T, local string) {
	c := sbx.Exec{}
	for _, k := range []struct {
		ref, kind string
		src       sbx.KitSource
	}{
		{shell, "workload", sbx.KitOCI},
		{local, "mixin", sbx.KitLocal},
		{githubSSH, "mixin", sbx.KitOCI},
		{gitKit, "mixin", sbx.KitGit},
	} {
		if _, src, err := sbx.NormalizeKit(k.ref); err != nil || src != k.src {
			t.Errorf("NormalizeKit(%s) = %v, %v; want %v", k.ref, src, err, k.src)
		}
		if r := sbx.CheckKit(ctx, c, k.ref, k.kind); !r.Verified {
			t.Errorf("CheckKit(%s, %s) not verified: %+v", k.ref, k.kind, r)
		}
	}
	if info, err := c.InspectKit(ctx, local); err != nil || info.Title() != "Warden compat local" {
		t.Errorf("InspectKit(local) = %+v, %v; want the title Warden compat local", info, err)
	}
}

func testErrors(ctx context.Context, t *testing.T, root string) {
	c := sbx.Exec{}
	if _, err := c.InspectKit(ctx, filepath.Join(root, "missing-kit")); !oneLine(err) {
		t.Errorf("missing kit: %q, want one line without sbx's hints", err)
	}
	if _, err := c.Inspect(ctx, "warden-compat-missing"); !oneLine(err) {
		t.Errorf("missing sandbox: %q, want one line without sbx's hints", err)
	}
}

// testWorkloadOnly covers a sandbox without mixins: sbx does not assemble it, so it has no -kit-N images.
func testWorkloadOnly(ctx context.Context, t *testing.T, out *outputs, project string) {
	spec := sbx.CreateSpec{Name: "warden-compat-workload", Workload: shell, Project: project}
	create(ctx, t, spec)
	out.wantSync(ctx, t, "workload-only", spec.Name, config.Profile{Workload: shell})
	out.wantSync(ctx, t, "workload-only-changed", spec.Name, config.Profile{Workload: shellOther}, Change{KitChanged, shellOther})
	remove(ctx, t, spec.Name)
}

// testMixins takes a sandbox with a mixin from every source through its life.
func testMixins(ctx context.Context, t *testing.T, out *outputs, project, local string) {
	c := sbx.Exec{}
	p := config.Profile{Workload: shell, Mixins: []string{local, githubSSH, gitKit}}
	spec := sbx.CreateSpec{Name: "warden-compat-mixins", Workload: p.Workload, Project: project, Mixins: p.Mixins}
	create(ctx, t, spec)

	list, err := c.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if g := sbx.Group(list, []string{project})[project]; len(g) != 1 || g[0].Name != spec.Name {
		t.Errorf("Group(%s) = %+v, want only %s", project, g, spec.Name)
	}

	// Every mixin left a file in the sandbox.
	var stdout, stderr strings.Builder
	run := sbx.RunSpec{Name: spec.Name, Exists: true, AgentArgs: []string{"-c",
		"cat /etc/warden-compat-local /etc/motd /usr/share/github-ssh/known_hosts"}}
	if err := c.Run(ctx, run, strings.NewReader(""), &stdout, &stderr); err != nil {
		t.Errorf("Run: %v", err)
	}
	for _, want := range []string{"local one", "hello world", "github.com ssh-"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("the sandbox lacks a mixin's file: no %q in\n%s\nstderr: %s", want, stdout.String(), stderr.String())
		}
	}

	out.wantSync(ctx, t, "mixins", spec.Name, p)

	p.Mixins = []string{local, githubSSHNew, gitKit}
	out.wantSync(ctx, t, "registry-kit-changed", spec.Name, p, Change{KitChanged, githubSSHNew})

	writeKit(t, local, "Warden compat local", "local two")
	out.wantSync(ctx, t, "local-kit-edited", spec.Name, p, Change{KitChanged, local}, Change{KitChanged, githubSSHNew})

	// An update is a remove and a create.
	remove(ctx, t, spec.Name)
	spec.Mixins = p.Mixins
	create(ctx, t, spec)
	out.wantSync(ctx, t, "updated", spec.Name, p)
	remove(ctx, t, spec.Name)
}

// create creates a sandbox, checks that sbx lists its kits, and removes it when the test ends early.
func create(ctx context.Context, t *testing.T, spec sbx.CreateSpec) {
	t.Helper()
	c := sbx.Exec{}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		if list, err := c.List(ctx); err == nil && !listed(list, spec.Name) {
			return
		}
		if err := c.Remove(ctx, spec.Name); err != nil {
			t.Errorf("cleanup: removing %s: %v", spec.Name, err)
		}
	})
	if err := c.Create(ctx, spec); err != nil {
		t.Fatalf("Create: %v", err)
	}
	in, err := c.Inspect(ctx, spec.Name)
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	t.Logf("sbx inspect: image %s, kits %v", in.Image, in.Kits)
	if len(in.Kits) != 1+len(spec.Mixins) {
		t.Fatalf("Inspect kits = %v, want the workload and %d mixins", in.Kits, len(spec.Mixins))
	}
}

func remove(ctx context.Context, t *testing.T, name string) {
	t.Helper()
	c := sbx.Exec{}
	if err := c.Remove(ctx, name); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if list, err := c.List(ctx); err != nil {
		t.Fatalf("List after rm: %v", err)
	} else if listed(list, name) {
		t.Fatalf("%s is still listed after rm", name)
	}
}

// outputs saves sbx's raw answers, one directory per sync check (a scenario).
type outputs struct {
	dir  string
	kits map[string][]byte // `sbx kit inspect` by reference: pinned kits are asked for once
}

// scenario is scenario.json: the profile a sandbox was checked against and the expected result.
type scenario struct {
	Workload string
	Mixins   []string
	State    string
	Changes  []string
}

// wantSync saves the answers a sync check of sandbox name against p reads, then runs the check:
// in sync, or out of date with changes.
func (o *outputs) wantSync(ctx context.Context, t *testing.T, dir, name string, p config.Profile, changes ...Change) {
	t.Helper()
	want := Status{State: InSync}
	if len(changes) > 0 {
		want = Status{State: OutOfDate, Changes: changes}
	}
	st := Gather(ctx, sbx.Exec{}, name, p)

	sc := scenario{Workload: p.Workload, Mixins: p.Mixins, State: want.State.String()}
	for _, c := range want.Changes {
		sc.Changes = append(sc.Changes, c.String())
	}
	b, err := json.MarshalIndent(sc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	o.write(t, dir, "scenario.json", append(b, '\n'))
	for _, id := range append([]string{p.Workload}, p.Mixins...) {
		out, ok := o.kits[id]
		if !ok {
			out = raw(ctx, t, "kit", "inspect", id, "--json")
			if !filepath.IsAbs(id) {
				o.kits[id] = out
			}
		}
		o.write(t, dir, "kit-inspect-"+kitFile(id)+".json", out)
	}
	o.write(t, dir, "inspect.json", raw(ctx, t, "inspect", name, "--json"))
	o.write(t, dir, "template-ls.json", raw(ctx, t, "template", "ls", "--json"))

	if !reflect.DeepEqual(st, want) {
		t.Errorf("%s: %v %v %s, want %v %v", dir, st.State, st.Changes, st.Reason, want.State, want.Changes)
	}
}

func (o *outputs) write(t *testing.T, scenario, file string, b []byte) {
	t.Helper()
	dir := filepath.Join(o.dir, scenario)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, file), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// raw is what sbx prints, unparsed.
func raw(ctx context.Context, t *testing.T, args ...string) []byte {
	t.Helper()
	out, err := exec.CommandContext(ctx, "sbx", append([]string{"--no-input"}, args...)...).Output()
	if err != nil {
		t.Errorf("sbx %s: %v", strings.Join(args, " "), err)
	}
	return out
}

// kitFile is a short file name for a kit reference: shell, github-ssh, motd, warden-compat-local.
func kitFile(ref string) string {
	ref, _, _ = strings.Cut(filepath.ToSlash(ref), "@")
	return ref[strings.LastIndex(ref, "/")+1:]
}

func listed(list []sbx.Sandbox, name string) bool {
	return slices.ContainsFunc(list, func(s sbx.Sandbox) bool { return s.Name == name })
}

// oneLine reports whether err is a cleaned sbx error: one line, without "error:" or sbx's "try:" hints.
func oneLine(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return s != "" && !strings.Contains(s, "\n") && !strings.Contains(s, "try: sbx kit") &&
		!strings.HasPrefix(strings.ToLower(s), "error:")
}

// kitYAML is a v3 mixin whose image holds /etc/<stem> with text, so other text is a new image.
func kitYAML(title, stem, text string) string {
	return `# syntax=docker/sandbox-kit:3
schemaVersion: "3"
displayName: ` + title + `
description: A kit for warden's sbx compatibility test
kind: mixin
version: "1.0.0"
build: |
  FROM ` + busybox + ` AS build
  RUN mkdir -p /out/etc && echo "` + text + `" > /out/etc/` + stem + `
  FROM scratch
  COPY --from=build /out/ /
`
}

// writeKit writes a local kit directory, named after the directory as sbx's examples are.
func writeKit(t *testing.T, dir, title, text string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	stem := filepath.Base(dir)
	if err := os.WriteFile(filepath.Join(dir, stem+".yaml"), []byte(kitYAML(title, stem, text)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// testLog sends what sbx prints during create, rm and kit inspect to the test log.
type testLog struct{ t *testing.T }

func (l testLog) Write(b []byte) (int, error) {
	for _, line := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		l.t.Log("sbx: " + line)
	}
	return len(b), nil
}
