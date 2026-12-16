package launch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/siba-dev/warden/internal/config"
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
	if err := Start(context.Background(), f, p, func(s string) { said = append(said, s) }, nil, nil, nil); err != nil {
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
	if err := Start(context.Background(), f, p, func(string) {}, nil, nil, nil); err != nil {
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
		err := Start(context.Background(), c.f, p, func(string) {}, nil, nil, nil)
		if err == nil || !strings.Contains(err.Error(), c.want) || len(ran) != 0 {
			t.Errorf("%s: err = %v, ran %v", c.name, err, ran)
		}
	}
}
