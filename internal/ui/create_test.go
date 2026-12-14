package ui

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/sbx"
)

var (
	appDir   = filepath.Join(string(filepath.Separator)+"work", "app")
	otherApp = filepath.Join(string(filepath.Separator)+"other", "app")
	pyKit    = filepath.Join(string(filepath.Separator)+"kits", "py")
)

// createStore has two projects, a profile "Web dev" (sbx/claude plus a local mixin) and no assignments.
func createStore() *config.Store {
	return &config.Store{
		Dirs: []string{appDir, otherApp},
		Kits: []config.Kit{
			{ID: "sbx/claude", Kind: config.KindWorkload, Name: "Claude"},
			{ID: pyKit, Kind: config.KindMixin, Name: "Python"},
		},
		Profiles: []config.Profile{{Name: "Web dev", Workload: "sbx/claude", Mixins: []string{pyKit}}},
	}
}

func okKits() map[string]sbx.KitImage {
	return map[string]sbx.KitImage{"sbx/claude": {}, pyKit: {}}
}

func loaded(m Model) Model { return settle(m, m.fetch()) }

func TestAssignProfileAndCreate(t *testing.T) {
	var created []sbx.CreateSpec
	store := createStore()
	m := loaded(New(store, sbx.Fake{KitImages: okKits(), Created: &created}))

	if m = press(t, m, "c"); !strings.Contains(plain(m), "no profile") || len(created) != 0 {
		t.Fatalf("c without a profile should say so:\n%s", plain(m))
	}
	if !strings.Contains(plain(m), "none · press s") {
		t.Errorf("details should offer s:\n%s", plain(m))
	}

	m = press(t, m, "s")
	if out := plain(m); !strings.Contains(out, "Profile") || !strings.Contains(out, "Web dev") || !strings.Contains(out, "none") {
		t.Fatalf("chooser:\n%s", out)
	}
	m = press(t, m, "down", "enter")
	if store.ProfileOf(appDir) != "Web dev" {
		t.Fatalf("assigned = %v", store.Assigned)
	}
	if out := plain(m); !strings.Contains(out, "web-dev-app · not created · press c") {
		t.Errorf("details should name the sandbox:\n%s", out)
	}

	m = press(t, m, "c")
	want := []sbx.CreateSpec{{Name: "web-dev-app", Workload: "sbx/claude", Project: appDir, Mixins: []string{pyKit}}}
	if !reflect.DeepEqual(created, want) {
		t.Errorf("created %+v, want %+v", created, want)
	}
	if out := plain(m); !strings.Contains(out, "✓ created web-dev-app") || m.job != nil {
		t.Errorf("result:\n%s", out)
	}

	// s again starts on the current profile; choosing none clears it.
	m = press(t, m, "s")
	if m.chooser.cursor != 1 {
		t.Errorf("chooser starts at %d", m.chooser.cursor)
	}
	if m = press(t, m, "up", "enter"); store.ProfileOf(appDir) != "" {
		t.Error("none should clear the profile")
	}
}

func TestCreateStopsOnABrokenKit(t *testing.T) {
	var created []sbx.CreateSpec
	store := createStore()
	store.Assigned = map[string]string{appDir: "Web dev"}
	kits := okKits()
	delete(kits, pyKit)
	m := press(t, loaded(New(store, sbx.Fake{KitImages: kits, Created: &created})), "c")
	if out := plain(m); !strings.Contains(out, "kit "+pyKit) || len(created) != 0 {
		t.Errorf("a kit that fails kit inspect must stop it before create (%d created):\n%s", len(created), out)
	}
}

func TestCreateRefusals(t *testing.T) {
	for name, c := range map[string]struct {
		mod  func(s *config.Store, f *sbx.Fake)
		want string
	}{
		"clash": {func(s *config.Store, _ *sbx.Fake) {
			s.Assigned[otherApp] = "Web dev"
		}, "is also the sandbox name of"},
		"removed profile": {func(s *config.Store, _ *sbx.Fake) {
			s.Assigned[appDir] = "Gone"
		}, "was removed"},
		"missing kit": {func(s *config.Store, _ *sbx.Fake) {
			s.Kits = s.Kits[:1]
		}, "not in the catalog"},
		"exists": {func(_ *config.Store, f *sbx.Fake) {
			f.Sandboxes = []sbx.Sandbox{{Name: "web-dev-app", Status: "stopped", Workspaces: []string{appDir}}}
		}, "already exists"},
	} {
		var created []sbx.CreateSpec
		store := createStore()
		store.Assigned = map[string]string{appDir: "Web dev"}
		f := sbx.Fake{KitImages: okKits(), Created: &created}
		c.mod(store, &f)
		m := press(t, loaded(New(store, f)), "c")
		if out := plain(m); !strings.Contains(out, c.want) || len(created) != 0 {
			t.Errorf("%s: want %q, %d created:\n%s", name, c.want, len(created), out)
		}
	}
}

func TestClashIsShownOnBothProjects(t *testing.T) {
	store := createStore()
	store.Assigned = map[string]string{appDir: "Web dev", otherApp: "Web dev"}
	m := loaded(New(store, sbx.Fake{}))
	m.w = 140
	for i := range 2 {
		m.cursor = i
		if out := plain(m); !strings.Contains(out, "rename a folder or") {
			t.Errorf("project %d should show the clash:\n%s", i, out)
		}
	}
}

func TestCreateCanBeStopped(t *testing.T) {
	store := createStore()
	store.Assigned = map[string]string{appDir: "Web dev"}
	m := loaded(New(store, sbx.Fake{KitImages: okKits()}))
	n, cmd := m.key(key("c"))
	m = n.(Model)
	if m.job == nil || cmd == nil || !strings.Contains(plain(m), "creating web-dev-app") {
		t.Fatalf("job not started:\n%s", plain(m))
	}
	if n, _ = m.key(key("c")); !strings.Contains(plain(n.(Model)), "already creating") {
		t.Error("a second c must not start another")
	}
	n, _ = m.key(key("esc"))
	m = settle(n.(Model), cmd) // the command sees the cancelled context
	if out := plain(m); !strings.Contains(out, "stopped creating web-dev-app") || m.job != nil {
		t.Errorf("after esc:\n%s", out)
	}
}

func TestCreateSandboxHonoursCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var created []sbx.CreateSpec
	err := createSandbox(ctx, sbx.Fake{KitImages: okKits(), Created: &created}, sbx.CreateSpec{Workload: "sbx/claude"})
	// The fake ignores ctx, so create runs, but the result is reported as cancelled.
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}
