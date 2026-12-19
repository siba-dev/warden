package kitsync

import (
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

// TestRealSbx runs warden's sbx client against the real sbx, the way warden uses it: it checks a
// local kit, creates a sandbox from a profile (a registry workload and that kit), lists and
// traces it, edits the kit and expects the sandbox to be out of date, updates it (remove and
// create, as the UI does) and expects it in sync again, then removes it. It needs a working sbx
// (KVM on Linux, signed in) and takes minutes, so it is skipped unless WARDEN_SBX_E2E is set.
// The sbx-e2e workflow runs it; to run it yourself (it creates and removes one sandbox):
//
//	WARDEN_SBX_E2E=1 go test -run TestRealSbx -v -timeout 30m ./internal/kitsync
//
// WARDEN_SBX_E2E_WORKLOAD picks the workload kit (default sbx/shell, which needs no credentials).
func TestRealSbx(t *testing.T) {
	if os.Getenv("WARDEN_SBX_E2E") == "" {
		t.Skip("set WARDEN_SBX_E2E=1 to test against the real sbx (creates and removes a sandbox)")
	}
	workload := os.Getenv("WARDEN_SBX_E2E_WORKLOAD")
	if workload == "" {
		workload = "sbx/shell"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	ctx = sbx.WithLog(ctx, testLog{t})
	c := sbx.Exec{}

	root := t.TempDir()
	project := filepath.Join(root, "project")
	if err := os.Mkdir(project, 0o755); err != nil {
		t.Fatal(err)
	}
	kit := filepath.Join(root, "warden-e2e-kit")
	writeKit(t, kit, "one")
	p := config.Profile{Name: "e2e", Workload: workload, Mixins: []string{kit}}
	name := fmt.Sprintf("warden-e2e-%d", time.Now().Unix())
	spec := sbx.CreateSpec{Name: name, Workload: p.Workload, Project: project, Mixins: p.Mixins}

	step(t, "kit inspect (catalog)")
	info, err := c.InspectKit(ctx, kit)
	if err != nil {
		t.Fatalf("InspectKit(%s): %v", kit, err)
	}
	if info.Kind != "mixin" || info.Title() != "Warden e2e kit" {
		t.Errorf("InspectKit = %+v, want a mixin titled %q", info, "Warden e2e kit")
	}
	winfo, err := c.InspectKit(ctx, workload)
	if err != nil {
		t.Fatalf("InspectKit(%s): %v", workload, err)
	}
	if winfo.Kind != "workload" {
		t.Errorf("InspectKit(%s) kind = %q, want workload", workload, winfo.Kind)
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

	step(t, "ls")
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

	step(t, "sync check, unchanged")
	if st := Gather(ctx, c, name, p); st.State != InSync {
		t.Fatalf("new sandbox: %v %v %s", st.State, st.Changes, st.Reason)
	}

	step(t, "sync check, kit edited")
	writeKit(t, kit, "two")
	st := Gather(ctx, c, name, p)
	if want := []Change{{KitChanged, kit}}; st.State != OutOfDate || !reflect.DeepEqual(st.Changes, want) {
		t.Fatalf("after editing the kit: %v %v %s, want out of date %v", st.State, st.Changes, st.Reason, want)
	}

	step(t, "update (remove and create)")
	if err := create(ctx, c, name, spec); err != nil {
		t.Fatalf("update: %v", err)
	}
	if st := Gather(ctx, c, name, p); st.State != InSync {
		t.Fatalf("updated sandbox: %v %v %s", st.State, st.Changes, st.Reason)
	}

	step(t, "sync check, mixin removed from the profile")
	p2 := config.Profile{Name: p.Name, Workload: p.Workload}
	if st := Gather(ctx, c, name, p2); st.State != OutOfDate || !reflect.DeepEqual(st.Changes, []Change{{KitRemoved, kitRef(ctx, t, c, name, kit)}}) {
		t.Errorf("profile without the mixin: %v %v %s", st.State, st.Changes, st.Reason)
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

// kitRef is how `sbx inspect` lists the local kit (a path or the kit's name, by sbx version).
func kitRef(ctx context.Context, t *testing.T, c sbx.Client, name, kit string) string {
	t.Helper()
	in, err := c.Inspect(ctx, name)
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	t.Logf("sbx inspect: image %s, kits %v", in.Image, in.Kits)
	if len(in.Kits) != 2 {
		t.Fatalf("Inspect kits = %v, want the workload and the kit", in.Kits)
	}
	return in.Kits[1]
}

// writeKit writes a v3 mixin kit whose image holds one file with text, so other text is a new image.
func writeKit(t *testing.T, dir, text string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := `# syntax=docker/sandbox-kit:3
schemaVersion: "3"
displayName: Warden e2e kit
description: A kit warden's end-to-end test edits to see a sandbox go out of date
kind: mixin
version: "1.0.0"
build: |
  FROM busybox:1.37 AS build
  RUN mkdir -p /out/etc && echo "` + text + `" > /out/etc/warden-e2e
  FROM scratch
  COPY --from=build /out/ /
`
	if err := os.WriteFile(filepath.Join(dir, filepath.Base(dir)+".yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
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
