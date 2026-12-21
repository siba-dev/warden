package kitsync

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/sbx"
)

// gitKit is a mixin from Docker's kit examples, pinned to a commit so it never changes under the test.
const gitKit = "git+https://github.com/docker/sandbox-kit-spec.git#ref=a09a310bee80ce8d680437a04e5c0f0c889403f6&dir=examples/motd"

// The registry kits: both have more than one version, so a profile can name another version than
// the sandbox was created from. To warden that is the same kit with other content, as when a tag
// such as latest moves. githubSSH is only a few kilobytes.
const (
	shell        = "sbx/shell"
	shellOther   = "sbx/shell:1.0.0"
	githubSSH    = "sbx/github-ssh:1.2.0"
	githubSSHNew = "sbx/github-ssh:1.2.1"
)

// TestSbxCompatibility runs warden's sbx client against the real sbx. It checks what depends on
// sbx: its JSON, its error messages and how a sandbox is traced to the kits it was built from.
// What warden makes of that (mixins added, removed, reordered, broken kits) is unit-tested.
// It needs a working sbx (KVM on Linux, signed in, git kits from github.com/docker/ allowed) and
// an SSH agent, with or without keys (for sbx/github-ssh), and takes minutes, so it is skipped unless WARDEN_SBX_COMPATIBILITY is set. The sbx-compatibility
// workflow runs it for every supported sbx version; to run it yourself (it creates and removes
// two sandboxes):
//
//	WARDEN_SBX_COMPATIBILITY=1 go test -run TestSbxCompatibility -v -timeout 30m ./internal/kitsync
func TestSbxCompatibility(t *testing.T) {
	if os.Getenv("WARDEN_SBX_COMPATIBILITY") == "" {
		t.Skip("set WARDEN_SBX_COMPATIBILITY=1 to test against the real sbx (creates and removes two sandboxes)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	root := t.TempDir()
	local := filepath.Join(root, "warden-compat-local")
	writeKit(t, local, "Warden compat local", "local one")

	t.Run("kits", func(t *testing.T) { testKits(sbx.WithLog(ctx, testLog{t}), t, local) })
	t.Run("errors", func(t *testing.T) { testErrors(sbx.WithLog(ctx, testLog{t}), t, root) })
	t.Run("workload only", func(t *testing.T) { testWorkloadOnly(sbx.WithLog(ctx, testLog{t}), t) })
	t.Run("mixins", func(t *testing.T) { testMixins(sbx.WithLog(ctx, testLog{t}), t, local) })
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

// testWorkloadOnly covers a sandbox without mixins, which sbx v0.57.0 no longer assembles.
func testWorkloadOnly(ctx context.Context, t *testing.T) {
	spec := sbx.CreateSpec{Name: sandboxName("workload"), Workload: shell, Project: t.TempDir()}
	create(ctx, t, spec)
	wantSync(ctx, t, spec.Name, config.Profile{Workload: shell})
	wantSync(ctx, t, spec.Name, config.Profile{Workload: shellOther}, Change{KitChanged, shellOther})
	remove(ctx, t, spec.Name)
}

// testMixins takes a sandbox with a mixin from every source through its life.
func testMixins(ctx context.Context, t *testing.T, local string) {
	c := sbx.Exec{}
	project := t.TempDir()
	p := config.Profile{Workload: shell, Mixins: []string{local, githubSSH, gitKit}}
	spec := sbx.CreateSpec{Name: sandboxName("mixins"), Workload: p.Workload, Project: project, Mixins: p.Mixins}
	create(ctx, t, spec)

	list, err := c.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if g := sbx.Group(list, []string{project})[project]; len(g) != 1 || g[0].Name != spec.Name {
		t.Errorf("Group(%s) = %+v, want only %s", project, g, spec.Name)
	}

	// Every mixin left a file in the sandbox.
	var out, errb strings.Builder
	run := sbx.RunSpec{Name: spec.Name, Exists: true, AgentArgs: []string{"-c",
		"cat /etc/warden-compat-local /etc/motd /usr/share/github-ssh/known_hosts"}}
	if err := c.Run(ctx, run, strings.NewReader(""), &out, &errb); err != nil {
		t.Errorf("Run: %v", err)
	}
	for _, want := range []string{"local one", "hello world", "github.com ssh-"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the sandbox lacks a mixin's file: no %q in\n%s\nstderr: %s", want, out.String(), errb.String())
		}
	}

	wantSync(ctx, t, spec.Name, p)

	p.Mixins = []string{local, githubSSHNew, gitKit}
	wantSync(ctx, t, spec.Name, p, Change{KitChanged, githubSSHNew})

	writeKit(t, local, "Warden compat local", "local two")
	wantSync(ctx, t, spec.Name, p, Change{KitChanged, local}, Change{KitChanged, githubSSHNew})

	// An update is a remove and a create.
	remove(ctx, t, spec.Name)
	spec.Mixins = p.Mixins
	create(ctx, t, spec)
	wantSync(ctx, t, spec.Name, p)
	remove(ctx, t, spec.Name)
}

func sandboxName(what string) string {
	return fmt.Sprintf("warden-compat-%s-%d", what, time.Now().Unix())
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

// wantSync runs the sync check of sandbox name against p: in sync, or out of date with changes.
func wantSync(ctx context.Context, t *testing.T, name string, p config.Profile, changes ...Change) {
	t.Helper()
	want := Status{State: InSync}
	if len(changes) > 0 {
		want = Status{State: OutOfDate, Changes: changes}
	}
	if st := Gather(ctx, sbx.Exec{}, name, p); !reflect.DeepEqual(st, want) {
		t.Errorf("sync check against %s %v: %v %v %s, want %v %v", p.Workload, p.Mixins, st.State, st.Changes, st.Reason, want.State, want.Changes)
	}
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
  FROM busybox:1.37 AS build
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
