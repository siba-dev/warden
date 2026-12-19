package kitsync

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/sbx"
)

// The data of a real run: a sandbox created as `sbx create claude . --kit ./example-kit`.
const (
	claudeDigest = "sha256:cf5c935feb40b054392a6ff5855e83250cf229a539cd5c1cb2618743ed2f2522"
	kitDigest    = "sha256:bfdf2bd945a28f1cb35997fe420ed23615b00819a20158cdc661cdf0b0a6f01a"
	kitSrc       = "sbx-kit-src:example-kit-9eb78e1eae6a"
)

var (
	root     = filepath.Join(string(filepath.Separator)+"kits", "") // an absolute path on Unix
	kitPath  = abs("example-kit")
	toolPath = abs("tools")
)

func abs(name string) string {
	p, _ := filepath.Abs(filepath.Join(root, name))
	return p
}

func digest(c string) string { return "sha256:" + strings.Repeat(c, 64) }

// world is a sandbox built from sbx/claude, example-kit and tools, all unchanged since.
type world struct {
	profile config.Profile
	refs    []string
	applied []sbx.AppliedKit
	current map[string]Current
	ts      []sbx.Template
}

func newWorld() *world {
	return &world{
		profile: config.Profile{Name: "Dev", Workload: "sbx/claude", Mixins: []string{kitPath, toolPath}},
		refs:    []string{"docker.io/sbx/claude@" + claudeDigest, kitPath, toolPath},
		applied: []sbx.AppliedKit{
			{Index: 0, Digest: claudeDigest},
			{Index: 1, Digest: digest("1"), SourceTags: []string{"tools-111111111111"}}, // not in refs' order
			{Index: 2, Digest: kitDigest, SourceTags: []string{"example-kit-9eb78e1eae6a"}},
		},
		current: map[string]Current{
			"sbx/claude": {Image: sbx.KitImage{Image: "docker.io/sbx/claude@" + claudeDigest, Digest: claudeDigest}},
			kitPath:      {Image: sbx.KitImage{Image: kitSrc}},
			toolPath:     {Image: sbx.KitImage{Image: "sbx-kit-src:tools-111111111111"}},
		},
		ts: []sbx.Template{
			{Repository: "docker.io/library/sbx-kit-src", Tag: "example-kit-9eb78e1eae6a", Digest: kitDigest},
			{Repository: "docker.io/library/sbx-kit-src", Tag: "example-kit-1b7d02c3e9aa", Digest: kitDigest},
			{Repository: "docker.io/library/sbx-kit-src", Tag: "example-kit-e81f4c6d2b70", Digest: digest("9")},
			{Repository: "docker.io/library/sbx-kit-src", Tag: "tools-111111111111", Digest: digest("1")},
			{Repository: "docker.io/library/sbx-kit-src", Tag: "new-222222222222", Digest: digest("2")},
		},
	}
}

func (w *world) check() Status {
	return Check(Input{Profile: &w.profile, Refs: w.refs, Applied: w.applied, Current: w.current, Templates: w.ts})
}

func TestCheck(t *testing.T) {
	newPath := abs("new")
	for _, c := range []struct {
		name    string
		mod     func(w *world)
		state   State
		changes []Change
	}{
		{"unchanged", func(*world) {}, InSync, nil},
		{"new source tag, same image", func(w *world) {
			w.current[kitPath] = Current{Image: sbx.KitImage{Image: "sbx-kit-src:example-kit-1b7d02c3e9aa"}}
		}, InSync, nil},
		{"sbx v0.56.0 lists local kits by name", func(w *world) {
			w.refs[1], w.refs[2] = "example-kit", "tools"
		}, InSync, nil},
		{"profile names the registry kit with a tag", func(w *world) {
			w.profile.Workload = "docker.io/sbx/claude:latest"
			w.current["docker.io/sbx/claude:latest"] = w.current["sbx/claude"]
		}, InSync, nil},
		{"kit edited", func(w *world) {
			w.current[kitPath] = Current{Image: sbx.KitImage{Image: "sbx-kit-src:example-kit-e81f4c6d2b70"}}
		}, OutOfDate, []Change{{KitChanged, kitPath}}},
		{"kit edited, not built yet", func(w *world) {
			w.current[kitPath] = Current{Image: sbx.KitImage{Image: "sbx-kit-src:example-kit-ffffffffffff"}}
		}, OutOfDate, []Change{{KitChanged, kitPath}}},
		{"kit edited, listed by name", func(w *world) {
			w.refs[1] = "example-kit"
			w.current[kitPath] = Current{Image: sbx.KitImage{Image: "sbx-kit-src:example-kit-e81f4c6d2b70"}}
		}, OutOfDate, []Change{{KitChanged, kitPath}}},
		{"registry tag moved", func(w *world) {
			w.current["sbx/claude"] = Current{Image: sbx.KitImage{Image: "docker.io/sbx/claude@" + digest("3"), Digest: digest("3")}}
		}, OutOfDate, []Change{{KitChanged, "sbx/claude"}}},
		{"mixin added", func(w *world) {
			w.profile.Mixins = append(w.profile.Mixins, newPath)
			w.current[newPath] = Current{Image: sbx.KitImage{Image: "sbx-kit-src:new-222222222222"}}
		}, OutOfDate, []Change{{KitAdded, newPath}}},
		{"mixin removed", func(w *world) {
			w.profile.Mixins = []string{kitPath}
		}, OutOfDate, []Change{{KitRemoved, toolPath}}},
		{"mixin replaced", func(w *world) {
			w.profile.Mixins = []string{kitPath, newPath}
			w.current[newPath] = Current{Image: sbx.KitImage{Image: "sbx-kit-src:new-222222222222"}}
		}, OutOfDate, []Change{{KitRemoved, toolPath}, {KitAdded, newPath}}},
		{"mixins reordered", func(w *world) {
			w.profile.Mixins = []string{toolPath, kitPath}
		}, OutOfDate, []Change{{Kind: KitsReordered}}},
		{"workload changed", func(w *world) {
			w.profile.Workload = "sbx/codex"
			w.current["sbx/codex"] = Current{Image: sbx.KitImage{Image: "docker.io/sbx/codex@" + digest("4"), Digest: digest("4")}}
		}, OutOfDate, []Change{{WorkloadChanged, "sbx/codex"}}},
		{"several changes", func(w *world) {
			w.profile.Mixins = []string{kitPath}
			w.current[kitPath] = Current{Image: sbx.KitImage{Image: "sbx-kit-src:example-kit-e81f4c6d2b70"}}
			w.current["sbx/claude"] = Current{Image: sbx.KitImage{Image: "docker.io/sbx/claude@" + digest("3"), Digest: digest("3")}}
		}, OutOfDate, []Change{{KitChanged, "sbx/claude"}, {KitChanged, kitPath}, {KitRemoved, toolPath}}},
		{"kit inspect failed", func(w *world) {
			w.current[toolPath] = Current{Err: errors.New("spec.yaml (or spec.yml) is required")}
		}, Unknown, nil},
		{"kit not inspected", func(w *world) { delete(w.current, toolPath) }, Unknown, nil},
		{"registry kit without a digest", func(w *world) {
			w.current["sbx/claude"] = Current{Image: sbx.KitImage{Image: "docker.io/sbx/claude:latest"}}
		}, Unknown, nil},
		{"no kits", func(w *world) { w.applied = nil }, Unknown, nil},
		{"no refs", func(w *world) { w.refs = nil }, Unknown, nil},
	} {
		w := newWorld()
		c.mod(w)
		got := w.check()
		if got.State != c.state || !reflect.DeepEqual(got.Changes, c.changes) {
			t.Errorf("%s: got %v %v (%s), want %v %v", c.name, got.State, got.Changes, got.Reason, c.state, c.changes)
		}
		if got.State == Unknown && got.Reason == "" {
			t.Errorf("%s: unknown without a reason", c.name)
		}
	}
}

func TestCheckProfileRemovedAndUntraceable(t *testing.T) {
	w := newWorld()
	if s := Check(Input{Refs: w.refs, Applied: w.applied}); s.State != ProfileRemoved {
		t.Errorf("no profile = %v", s.State)
	}
	s := Check(Input{Profile: &w.profile, AppliedErr: sbx.ErrUntraceable})
	if s.State != Unknown || !strings.Contains(s.Reason, "cannot trace") {
		t.Errorf("untraceable = %+v", s)
	}
}

// The same kit at another path: where sbx shows paths it is a replaced kit; where it shows kit
// names, it is the same kit, and its content decides.
func TestCheckMovedKit(t *testing.T) {
	w := newWorld()
	moved := abs("moved-example-kit")
	w.profile.Mixins = []string{moved, toolPath}
	w.current[moved] = w.current[kitPath]
	got := w.check()
	want := []Change{{KitRemoved, kitPath}, {KitAdded, moved}}
	if got.State != OutOfDate || !reflect.DeepEqual(got.Changes, want) {
		t.Errorf("by path: got %v %v, want %v", got.State, got.Changes, want)
	}
	w.refs[1] = "example-kit"
	if got := w.check(); got.State != InSync {
		t.Errorf("by name: got %v %v", got.State, got.Changes)
	}
}

func TestHelpers(t *testing.T) {
	for in, want := range map[string]string{
		"docker.io/sbx/claude@" + claudeDigest: "sbx/claude",
		"sbx/claude:latest":                    "sbx/claude",
		"docker.io/library/ubuntu:24.04":       "ubuntu",
		"localhost:5000/kits/py:1":             "localhost:5000/kits/py",
		"ghcr.io/org/kit":                      "ghcr.io/org/kit",
	} {
		if got := registryRepo(in); got != want {
			t.Errorf("registryRepo(%s) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		kitSrc: "example-kit",
		"docker.io/library/sbx-kit-src:my-kit-v2-0123456789ab": "my-kit-v2",
		"sbx-kit-src:short-123":                                "",
		"sbx-kit-src":                                          "",
	} {
		if got, _ := srcName(in); got != want {
			t.Errorf("srcName(%s) = %q, want %q", in, got, want)
		}
	}
	if s := (Change{KitChanged, "sbx/claude"}).String(); s != "sbx/claude: changed" {
		t.Errorf("change = %q", s)
	}
}

// A real sandbox (sbx v0.55.0): sbx/claude, the registry mixin sbx/gitlab and a local kit, listed
// in that order, unpinned gitlab, and the kit images numbered claude, local, gitlab.
func TestCheckRealOrder(t *testing.T) {
	gitlab, local := "sha256:5a28539affebbdd36409f66ad86ba598a6264efe3248dabfa397c03c47087c7c", "sha256:a9a2e728a97f71e097f3a14c801c66fe6629806ca6144a364ff7aa2c1b6ddb39"
	newWorld := func() Input {
		p := config.Profile{Name: "dev", Workload: "sbx/claude", Mixins: []string{"sbx/gitlab", kitPath}}
		return Input{
			Profile: &p,
			Refs:    []string{"docker.io/sbx/claude@" + claudeDigest, "sbx/gitlab", kitPath},
			Applied: []sbx.AppliedKit{{Index: 0, Digest: claudeDigest}, {Index: 1, Digest: local}, {Index: 2, Digest: gitlab}},
			Current: map[string]Current{
				"sbx/claude": {Image: sbx.KitImage{Image: "docker.io/sbx/claude@" + claudeDigest, Digest: claudeDigest}},
				"sbx/gitlab": {Image: sbx.KitImage{Image: "docker.io/sbx/gitlab@" + gitlab, Digest: gitlab}},
				kitPath:      {Image: sbx.KitImage{Image: "sbx-kit-src:example-kit-48d9c63c8762"}},
			},
			Templates: []sbx.Template{
				{Repository: "docker.io/library/sbx-kit-src", Tag: "example-kit-48d9c63c8762", Digest: local},
				{Repository: "docker.io/library/sbx-kit-src", Tag: "example-kit-000000000000", Digest: digest("7")},
			},
		}
	}
	if s := Check(newWorld()); s.State != InSync {
		t.Errorf("unchanged = %v %v %s", s.State, s.Changes, s.Reason)
	}
	in := newWorld()
	in.Current["sbx/gitlab"] = Current{Image: sbx.KitImage{Image: "docker.io/sbx/gitlab@" + digest("8"), Digest: digest("8")}}
	if s := Check(in); s.State != OutOfDate || !reflect.DeepEqual(s.Changes, []Change{{KitChanged, "sbx/gitlab"}}) {
		t.Errorf("gitlab moved = %v %v", s.State, s.Changes)
	}
	in = newWorld()
	in.Current[kitPath] = Current{Image: sbx.KitImage{Image: "sbx-kit-src:example-kit-000000000000"}}
	if s := Check(in); s.State != OutOfDate || !reflect.DeepEqual(s.Changes, []Change{{KitChanged, kitPath}}) {
		t.Errorf("local edited = %v %v", s.State, s.Changes)
	}
}

// A sandbox with only its workload, as sbx v0.57.0 builds it: sbx.AppliedKits gives the
// assembled image's digest as its one kit.
func TestCheckWorkloadOnly(t *testing.T) {
	p := config.Profile{Name: "Dev", Workload: "sbx/claude"}
	in := Input{
		Profile: &p,
		Refs:    []string{"docker.io/sbx/claude@" + claudeDigest},
		Applied: []sbx.AppliedKit{{Index: 0, Digest: claudeDigest}},
		Current: map[string]Current{"sbx/claude": {Image: sbx.KitImage{Image: "docker.io/sbx/claude@" + claudeDigest, Digest: claudeDigest}}},
	}
	if s := Check(in); s.State != InSync {
		t.Errorf("unchanged = %+v", s)
	}
	in.Current["sbx/claude"] = Current{Image: sbx.KitImage{Image: "docker.io/sbx/claude@" + digest("7"), Digest: digest("7")}}
	if s := Check(in); s.State != OutOfDate || !reflect.DeepEqual(s.Changes, []Change{{KitChanged, "sbx/claude"}}) {
		t.Errorf("new workload image = %+v", s)
	}
}
