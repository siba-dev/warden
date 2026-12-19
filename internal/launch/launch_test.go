package launch

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/kitsync"
	"github.com/siba-dev/warden/internal/sbx"
)

// world has two real directories: app (a project with profile "Web dev") and plain (no project),
// plus a project "bare" without a profile.
type world struct {
	store            *config.Store
	app, plain, bare string
	pyKit            string
}

func newWorld(t *testing.T) world {
	root := t.TempDir()
	w := world{app: filepath.Join(root, "app"), plain: filepath.Join(root, "plain"), bare: filepath.Join(root, "bare"),
		pyKit: filepath.Join(root, "kits", "py")}
	for _, d := range []string{w.app, w.plain, w.bare} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w.store = &config.Store{
		Dirs:     []string{w.app, w.bare},
		Assigned: map[string]string{w.app: "Web dev"},
		Kits: []config.Kit{
			{ID: "sbx/claude", Kind: config.KindWorkload, Name: "Claude"},
			{ID: w.pyKit, Kind: config.KindMixin, Name: "Python"},
		},
		Profiles: []config.Profile{
			{Name: "Web dev", Workload: "sbx/claude", Mixins: []string{w.pyKit}},
			{Name: "Bare", Workload: "sbx/claude"},
		},
	}
	return w
}

func TestResolve(t *testing.T) {
	w := newWorld(t)
	for _, c := range []struct {
		name, target, profile string
		wantName, wantDir     string
		project               bool
		mixins                []string
	}{
		{"project by path, its profile", w.app, "", "web-dev-app", w.app, true, []string{w.pyKit}},
		{"project by folder name", "APP", "", "web-dev-app", w.app, true, []string{w.pyKit}},
		{"project with another profile", w.app, "bare", "bare-app", w.app, true, nil},
		{"project without profile, given one", w.bare, "Bare", "bare-bare", w.bare, true, nil},
		{"plain directory with a profile", w.plain, "Web dev", "web-dev-plain", w.plain, false, []string{w.pyKit}},
	} {
		p, err := Resolve(w.store, c.target, c.profile)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if p.Spec.Name != c.wantName || p.Dir != c.wantDir || p.Spec.Project != c.wantDir || (p.Project != "") != c.project ||
			!reflect.DeepEqual(p.Spec.Mixins, c.mixins) || p.Spec.Workload != "sbx/claude" || p.Spec.Exists {
			t.Errorf("%s: got %+v", c.name, p)
		}
	}
}

func TestResolveCurrentDirectory(t *testing.T) {
	w := newWorld(t)
	t.Chdir(w.app)
	p, err := Resolve(w.store, "", "")
	if err != nil || p.Project != w.app || p.Spec.Name != "web-dev-app" {
		t.Errorf("got %+v, %v", p, err)
	}
}

func TestResolveRefusals(t *testing.T) {
	w := newWorld(t)
	file := filepath.Join(w.plain, "f.txt")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	clash := filepath.Join(w.plain, "app") // same folder name as project app
	if err := os.MkdirAll(clash, 0o755); err != nil {
		t.Fatal(err)
	}
	broken := *w.store
	broken.Profiles = append(append([]config.Profile{}, w.store.Profiles...), config.Profile{Name: "Broken", Workload: "gone/kit"})
	removed := *w.store
	removed.Assigned = map[string]string{w.app: "Old"}

	for _, c := range []struct {
		name         string
		store        *config.Store
		target, prof string
		want         string
	}{
		{"plain directory without profile", w.store, w.plain, "", "is not a warden project: choose a profile with --profile"},
		{"project without profile", w.store, w.bare, "", "has no profile"},
		{"unknown profile", w.store, w.app, "nope", `no profile named "nope" (profiles: Web dev, Bare)`},
		{"removed profile", &removed, w.app, "", "profile Old of project"},
		{"missing kit", &broken, w.app, "Broken", "not in the catalog: gone/kit"},
		{"not a directory", w.store, file, "Bare", "is not a directory"},
		{"unknown name", w.store, "nothing-here", "", "is neither a directory nor a project's folder name"},
		{"clash with a project", w.store, clash, "Web dev", "web-dev-app is also the sandbox name of"},
	} {
		_, err := Resolve(c.store, c.target, c.prof)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
}

func TestResolveAmbiguousFolderName(t *testing.T) {
	w := newWorld(t)
	other := filepath.Join(t.TempDir(), "app")
	w.store.Dirs = append(w.store.Dirs, other)
	if _, err := Resolve(w.store, "app", "Bare"); err == nil || !strings.Contains(err.Error(), "several projects") {
		t.Errorf("err = %v", err)
	}
}

func okKits(w world) map[string]sbx.KitImage {
	return map[string]sbx.KitImage{"sbx/claude": {}, w.pyKit: {}}
}

func TestStartCreatesWhenMissing(t *testing.T) {
	w := newWorld(t)
	var ran []sbx.RunSpec
	var said []string
	p, _ := Resolve(w.store, w.app, "")
	p.Spec.AgentArgs = []string{"--continue"}
	f := sbx.Fake{KitImages: okKits(w), Ran: &ran}
	if err := Start(context.Background(), f, p, Options{Say: func(s string) { said = append(said, s) }}, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if len(ran) != 1 || ran[0].Exists || ran[0].Name != "web-dev-app" || !reflect.DeepEqual(ran[0].AgentArgs, []string{"--continue"}) {
		t.Errorf("ran %+v", ran)
	}
	if len(said) != 2 || !strings.Contains(said[0], "Checking the kits") || !strings.Contains(said[1], "Creating web-dev-app") {
		t.Errorf("said %q", said)
	}
}

func TestStartAttachesWhenItExists(t *testing.T) {
	w := newWorld(t)
	var ran []sbx.RunSpec
	p, _ := Resolve(w.store, w.app, "")
	// No kit images: an existing sandbox is attached without checking kits.
	f := sbx.Fake{Ran: &ran, Sandboxes: []sbx.Sandbox{{Name: "web-dev-app", Workspaces: []string{w.app}}}}
	if err := Start(context.Background(), f, p, Options{}, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if len(ran) != 1 || !ran[0].Exists {
		t.Errorf("ran %+v", ran)
	}
}

func TestStartRefusals(t *testing.T) {
	w := newWorld(t)
	p, _ := Resolve(w.store, w.app, "")
	for _, c := range []struct {
		name string
		f    sbx.Fake
		want string
	}{
		{"name taken by another directory", sbx.Fake{KitImages: okKits(w), Sandboxes: []sbx.Sandbox{{Name: "web-dev-app", Workspaces: []string{w.plain}}}},
			"a sandbox named web-dev-app already exists for"},
		{"cloud sandbox of that name", sbx.Fake{KitImages: okKits(w), Sandboxes: []sbx.Sandbox{{Name: "web-dev-app", Detached: true}}},
			"exists for no local workspace"},
		{"broken kit", sbx.Fake{KitImages: map[string]sbx.KitImage{"sbx/claude": {}}}, "kit "},
		{"sbx fails", sbx.Fake{Err: errors.New("not signed in")}, "not signed in"},
	} {
		var ran []sbx.RunSpec
		c.f.Ran = &ran
		err := Start(context.Background(), c.f, p, Options{}, nil, nil, nil)
		if err == nil || !strings.Contains(err.Error(), c.want) || len(ran) != 0 {
			t.Errorf("%s: err = %v, ran %v", c.name, err, ran)
		}
	}
}

const (
	claudeDigest = "sha256:cf5c935feb40b054392a6ff5855e83250cf229a539cd5c1cb2618743ed2f2522"
	pyDigest     = "sha256:bfdf2bd945a28f1cb35997fe420ed23615b00819a20158cdc661cdf0b0a6f01a"
	newDigest    = "sha256:923e7a0e2f5e69d5dfa40a62a1bd7b6ee57e6bcd85c67c9b8431b36fff21c437"
)

// existing is sandbox web-dev-app of w.app, built from sbx/claude and w.pyKit. With edited
// set, the py kit builds to a new image now, so the sandbox is out of date.
func existing(w world, edited bool, ran *[]sbx.RunSpec, removed *[]string) sbx.Fake {
	py := sbx.KitImage{Image: "sbx-kit-src:py-9eb78e1eae6a"}
	if edited {
		py.Image = "sbx-kit-src:py-e81f4c6d2b70"
	}
	return sbx.Fake{
		Ran: ran, Removed: removed,
		Sandboxes: []sbx.Sandbox{{Name: "web-dev-app", Status: "running", Workspaces: []string{w.app}}},
		Inspected: map[string]sbx.Inspect{"web-dev-app": {
			Name: "web-dev-app", Image: "sandbox-kit-assembled:0b93ad1254685ade",
			Kits: []string{"docker.io/sbx/claude@" + claudeDigest, w.pyKit},
		}},
		TemplateList: []sbx.Template{
			{Repository: "docker.io/library/sandbox-kit-assembled", Tag: "0b93ad1254685ade-kit-0", Digest: claudeDigest},
			{Repository: "docker.io/library/sandbox-kit-assembled", Tag: "0b93ad1254685ade-kit-1", Digest: pyDigest},
			{Repository: "docker.io/library/sbx-kit-src", Tag: "py-9eb78e1eae6a", Digest: pyDigest},
			{Repository: "docker.io/library/sbx-kit-src", Tag: "py-e81f4c6d2b70", Digest: newDigest},
		},
		KitImages: map[string]sbx.KitImage{
			"sbx/claude": {Image: "docker.io/sbx/claude@" + claudeDigest, Digest: claudeDigest},
			w.pyKit:      py,
		},
	}
}

func TestStartAsksToUpdateAnOutOfDateSandbox(t *testing.T) {
	w := newWorld(t)
	p, _ := Resolve(w.store, w.app, "")
	for _, yes := range []bool{true, false} {
		var ran []sbx.RunSpec
		var removed []string
		var asked []string
		o := Options{Update: func(name string, st kitsync.Status, running bool) bool {
			asked = append(asked, name)
			if len(st.Changes) != 1 || !running {
				t.Errorf("asked with %+v, running %v", st, running)
			}
			return yes
		}}
		if err := Start(context.Background(), existing(w, true, &ran, &removed), p, o, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if len(asked) != 1 || len(ran) != 1 {
			t.Fatalf("yes=%v: asked %v, ran %+v", yes, asked, ran)
		}
		if yes && (!reflect.DeepEqual(removed, []string{"web-dev-app"}) || ran[0].Exists) {
			t.Errorf("update: removed %v, ran %+v", removed, ran)
		}
		if !yes && (len(removed) != 0 || !ran[0].Exists) {
			t.Errorf("as it is: removed %v, ran %+v", removed, ran)
		}
	}
}

func TestStartDoesNotAskWhenInSync(t *testing.T) {
	w := newWorld(t)
	p, _ := Resolve(w.store, w.app, "")
	var ran []sbx.RunSpec
	o := Options{Update: func(string, kitsync.Status, bool) bool { t.Error("asked about an in-sync sandbox"); return true }}
	if err := Start(context.Background(), existing(w, false, &ran, nil), p, o, nil, nil, nil); err != nil || len(ran) != 1 || !ran[0].Exists {
		t.Errorf("ran %+v, %v", ran, err)
	}
}

func TestStartRecreatesWithoutAsking(t *testing.T) {
	w := newWorld(t)
	p, _ := Resolve(w.store, w.app, "")
	var ran []sbx.RunSpec
	var removed []string
	if err := Start(context.Background(), existing(w, false, &ran, &removed), p, Options{Recreate: true}, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || len(ran) != 1 || ran[0].Exists {
		t.Errorf("removed %v, ran %+v", removed, ran)
	}
}

func TestUpdateStopsOnABrokenKitBeforeRemoving(t *testing.T) {
	w := newWorld(t)
	p, _ := Resolve(w.store, w.app, "")
	var ran []sbx.RunSpec
	var removed []string
	f := existing(w, false, &ran, &removed)
	delete(f.KitImages, w.pyKit)
	if err := Start(context.Background(), f, p, Options{Recreate: true}, nil, nil, nil); err == nil || len(removed) != 0 || len(ran) != 0 {
		t.Errorf("err %v, removed %v, ran %v", err, removed, ran)
	}
}

func TestReadLine(t *testing.T) {
	r := strings.NewReader("yes\r\nrest")
	if got := ReadLine(r); got != "yes" {
		t.Errorf("got %q", got)
	}
	if rest, _ := io.ReadAll(r); string(rest) != "rest" {
		t.Errorf("ReadLine took %q too far", rest)
	}
}

func TestStartShowsSbxOutputWhenRecreating(t *testing.T) {
	w := newWorld(t)
	p, _ := Resolve(w.store, w.app, "")
	var removed []string
	c := existing(w, true, nil, &removed)
	c.Output = "removed\n"
	var log strings.Builder
	if err := Start(context.Background(), c, p, Options{Recreate: true, Log: &log}, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if got := log.String(); got != "$ sbx rm --force web-dev-app\nremoved\n" {
		t.Errorf("log = %q", got)
	}
}
