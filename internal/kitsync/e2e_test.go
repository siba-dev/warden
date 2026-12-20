package kitsync

import (
	"archive/zip"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/sbx"
)

// gitKit is a mixin from Docker's kit examples, pinned to a commit so it never changes under the test.
const gitKit = "git+https://github.com/docker/sandbox-kit-spec.git#ref=a09a310bee80ce8d680437a04e5c0f0c889403f6&dir=examples/motd"

// TestRealSbx runs warden's sbx client against the real sbx, the way warden uses it, with a
// kit from every source warden accepts: a registry workload, and as mixins a local directory, a
// registry kit and a git kit. A local ZIP is only checked for the catalog: sbx reads a ZIP as a
// v2 kit, and v2 kits cannot go into a sandbox with v3 kits. It checks the kits, creates a
// sandbox, finds it, runs a command in it with `sbx run`, runs the sync check against profiles
// that differ from the sandbox in every way warden reports (a kit edited, added, removed,
// reordered), makes sure an update with a broken kit leaves the sandbox alone, updates it and
// removes it. It needs a working sbx (KVM on Linux, signed in, git kits from github.com/docker/
// allowed) and takes minutes, so it is skipped unless WARDEN_SBX_E2E is set. The sbx-e2e
// workflow runs it for every supported sbx version; to run it yourself (it creates and removes
// one sandbox):
//
//	WARDEN_SBX_E2E=1 go test -run TestRealSbx -v -timeout 30m ./internal/kitsync
func TestRealSbx(t *testing.T) {
	if os.Getenv("WARDEN_SBX_E2E") == "" {
		t.Skip("set WARDEN_SBX_E2E=1 to test against the real sbx (creates and removes a sandbox)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	ctx = sbx.WithLog(ctx, testLog{t})
	c := sbx.Exec{}

	root := t.TempDir()
	project := filepath.Join(root, "project")
	if err := os.Mkdir(project, 0o755); err != nil {
		t.Fatal(err)
	}
	local := filepath.Join(root, "warden-e2e-local")
	writeKit(t, local, "Warden e2e local", "local one")
	extra := filepath.Join(root, "warden-e2e-extra")
	writeKit(t, extra, "Warden e2e extra", "extra")
	zipKit := writeZipKit(t, root, "warden-e2e-zip")
	const workload, registry = "sbx/shell", "sbx/gitlab"

	mixins := []string{local, registry, gitKit}
	p := config.Profile{Name: "e2e", Workload: workload, Mixins: mixins}
	name := fmt.Sprintf("warden-e2e-%d", time.Now().Unix())
	spec := sbx.CreateSpec{Name: name, Workload: workload, Project: project, Mixins: mixins}

	step(t, "every kit source: classify and inspect for the catalog")
	for _, k := range []struct {
		ref, kind string
		src       sbx.KitSource
	}{
		{workload, "workload", sbx.KitOCI},
		{local, "mixin", sbx.KitLocal},
		{zipKit, "mixin", sbx.KitLocal},
		{registry, "mixin", sbx.KitOCI},
		{gitKit, "mixin", sbx.KitGit},
	} {
		if _, src, err := sbx.NormalizeKit(k.ref); err != nil || src != k.src {
			t.Errorf("NormalizeKit(%s) = %v, %v; want %v", k.ref, src, err, k.src)
		}
		r := sbx.CheckKit(ctx, c, k.ref, k.kind)
		t.Logf("%s: %+v", k.ref, r)
		if !r.Verified {
			t.Errorf("CheckKit(%s, %s) not verified: %+v", k.ref, k.kind, r)
		}
	}
	if info, err := c.InspectKit(ctx, local); err != nil || info.Title() != "Warden e2e local" {
		t.Errorf("InspectKit(local) = %+v, %v; want the title Warden e2e local", info, err)
	}
	if info, err := c.InspectKit(ctx, zipKit); err != nil || info.Title() != "warden-e2e-zip" || info.SchemaVersion != "2" {
		t.Errorf("InspectKit(zip) = %+v, %v; want the v2 kit warden-e2e-zip", info, err)
	}
	if t.Failed() {
		t.FailNow()
	}

	step(t, "error messages")
	if _, err := c.InspectKit(ctx, filepath.Join(root, "missing-kit")); !oneLine(err) {
		t.Errorf("missing kit: %q, want one line without sbx's hints", err)
	}
	if _, err := c.Inspect(ctx, name+"-missing"); !oneLine(err) {
		t.Errorf("missing sandbox: %q, want one line without sbx's hints", err)
	}

	step(t, "create")
	if err := create(ctx, c, "", spec); err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		if list, err := c.List(ctx); err == nil && find(list, name) == nil {
			return
		}
		if err := c.Remove(ctx, name); err != nil {
			t.Errorf("cleanup: removing %s: %v", name, err)
		}
	})
	in, err := c.Inspect(ctx, name)
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	t.Logf("sbx inspect: image %s, kits %v", in.Image, in.Kits)
	if len(in.Kits) != 1+len(mixins) {
		t.Fatalf("Inspect kits = %v, want the workload and %d mixins", in.Kits, len(mixins))
	}

	step(t, "ls and the project's sandbox")
	list, err := c.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	s := find(list, name)
	if s == nil {
		t.Fatalf("List has no %s: %+v", name, list)
	}
	if g := sbx.Group(list, []string{project}); len(g[project]) != 1 || g[project][0].Name != name {
		t.Errorf("Group(%s) = %+v, want %s (workspaces %v)", project, g[project], name, s.Workspaces)
	}

	step(t, "run a command in the sandbox (warden run on an existing sandbox)")
	var out, errb strings.Builder
	run := sbx.RunSpec{Name: name, Exists: true, AgentArgs: []string{"-c", "cat /etc/warden-e2e-* /etc/motd"}}
	if err := c.Run(ctx, run, strings.NewReader(""), &out, &errb); err != nil {
		t.Errorf("Run: %v\nstdout: %s\nstderr: %s", err, out.String(), errb.String())
	}
	for _, want := range []string{"local one", "hello world"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the sandbox lacks a kit's file: no %q in\n%s\nstderr: %s", want, out.String(), errb.String())
		}
	}

	step(t, "sync check against profiles")
	ref := func(i int) string { return in.Kits[1+i] } // how sbx lists mixin i
	for _, tc := range []struct {
		what   string
		mixins []string
		want   []Change
	}{
		{"the same profile", mixins, nil},
		{"a mixin added", append(append([]string(nil), mixins...), extra), []Change{{KitAdded, extra}}},
		{"the registry mixin removed", []string{local, gitKit}, []Change{{KitRemoved, ref(1)}}},
		{"the git mixin removed", []string{local, registry}, []Change{{KitRemoved, ref(2)}}},
		{"mixins reordered", []string{gitKit, registry, local}, []Change{{Kind: KitsReordered}}},
	} {
		p := config.Profile{Name: p.Name, Workload: workload, Mixins: tc.mixins}
		st := Gather(ctx, c, name, p)
		want := Status{State: InSync}
		if tc.want != nil {
			want = Status{State: OutOfDate, Changes: tc.want}
		}
		if !reflect.DeepEqual(st, want) {
			t.Errorf("%s: %v %v %s, want %v %v", tc.what, st.State, st.Changes, st.Reason, want.State, want.Changes)
		}
	}

	step(t, "sync check after editing the local kit")
	writeKit(t, local, "Warden e2e local", "local two")
	st := Gather(ctx, c, name, p)
	if want := []Change{{KitChanged, local}}; st.State != OutOfDate || !reflect.DeepEqual(st.Changes, want) {
		t.Fatalf("after editing the kit: %v %v %s, want out of date %v", st.State, st.Changes, st.Reason, want)
	}

	step(t, "an update with a broken kit keeps the sandbox")
	broken := filepath.Join(root, "warden-e2e-broken")
	if err := os.Mkdir(broken, 0o755); err != nil {
		t.Fatal(err)
	}
	bad := spec
	bad.Mixins = append(append([]string(nil), mixins...), broken)
	if err := create(ctx, c, name, bad); err == nil {
		t.Fatal("update with a kit that has no descriptor succeeded")
	} else {
		t.Logf("update refused: %v", err)
	}
	if list, err := c.List(ctx); err != nil || find(list, name) == nil {
		t.Fatalf("the sandbox is gone after a refused update (%v)", err)
	}

	step(t, "update (remove and create)")
	if err := create(ctx, c, name, spec); err != nil {
		t.Fatalf("update: %v", err)
	}
	if st := Gather(ctx, c, name, p); st.State != InSync {
		t.Fatalf("updated sandbox: %v %v %s", st.State, st.Changes, st.Reason)
	}

	step(t, "rm")
	if err := c.Remove(ctx, name); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if list, err := c.List(ctx); err != nil {
		t.Fatalf("List after rm: %v", err)
	} else if find(list, name) != nil {
		t.Errorf("%s is still listed after rm", name)
	}
}

// create does what the UI's update does: check every kit, remove the old sandbox, create.
func create(ctx context.Context, c sbx.Client, old string, spec sbx.CreateSpec) error {
	for _, id := range append([]string{spec.Workload}, spec.Mixins...) {
		if _, err := c.KitImage(ctx, id); err != nil {
			return fmt.Errorf("kit %s: %w", id, err)
		}
	}
	if old != "" {
		if err := c.Remove(ctx, old); err != nil {
			return fmt.Errorf("removing %s: %w", old, err)
		}
	}
	return c.Create(ctx, spec)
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
description: A kit for warden's end-to-end test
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

// writeZipKit writes a v2 mixin as a ZIP archive in dir and returns its path. sbx reads a ZIP
// with its v2 loader: it needs spec.yaml (v0.55.2: "spec.yaml (or spec.yml) is required") in
// the v2 grammar (v0.56.0 fails on a v3 build block).
func writeZipKit(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name+".zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("spec.yaml")
	if err == nil {
		_, err = w.Write([]byte(`schemaVersion: "2"
kind: mixin
name: ` + name + `
version: "1.0"
description: A ZIP kit for warden's end-to-end test
environment:
  variables:
    WARDEN_E2E: zip
`))
	}
	if err == nil {
		err = zw.Close()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func find(list []sbx.Sandbox, name string) *sbx.Sandbox {
	for i := range list {
		if list[i].Name == name {
			return &list[i]
		}
	}
	return nil
}

func step(t *testing.T, s string) { t.Logf("=== %s", s) }

// testLog sends what sbx prints during create, rm and kit inspect to the test log.
type testLog struct{ t *testing.T }

func (l testLog) Write(b []byte) (int, error) {
	for _, line := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		l.t.Log("sbx: " + line)
	}
	return len(b), nil
}
