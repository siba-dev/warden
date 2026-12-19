package ui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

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

func TestAssignProfile(t *testing.T) {
	store := createStore()
	m := loaded(New(store, sbx.Fake{KitImages: okKits()}))

	if m = press(t, m, "enter"); !strings.Contains(plain(m), "no profile") {
		t.Fatalf("enter without a profile should say so:\n%s", plain(m))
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
	if out := plain(m); !strings.Contains(out, "web-dev-app · not created · press enter to run") || strings.Contains(out, "create  ") {
		t.Errorf("details should name the sandbox, and there is no create key:\n%s", out)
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

func TestRunRefusals(t *testing.T) {
	for name, c := range map[string]struct {
		mod  func(s *config.Store)
		want string
	}{
		"clash":           {func(s *config.Store) { s.Assigned[otherApp] = "Web dev" }, "is also the sandbox name of"},
		"removed profile": {func(s *config.Store) { s.Assigned[appDir] = "Gone" }, "was removed"},
		"missing kit":     {func(s *config.Store) { s.Kits = s.Kits[:1] }, "not in the catalog"},
	} {
		store := createStore()
		store.Assigned = map[string]string{appDir: "Web dev"}
		c.mod(store)
		m := loaded(New(store, sbx.Fake{KitImages: okKits()}))
		var got *launchCmd
		captureExec(&m, &got)
		m = press(t, m, "enter")
		if out := plain(m); !strings.Contains(out, c.want) || got != nil {
			t.Errorf("%s: want %q, launched %v:\n%s", name, c.want, got != nil, out)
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

func TestUpdateCanBeStopped(t *testing.T) {
	w := newSyncWorld("stopped")
	w.fake.KitImages[pyKit] = sbx.KitImage{Image: "sbx-kit-src:py-e81f4c6d2b70"}
	m := press(t, w.model(), "u")
	n, cmd := m.key(key("y"))
	m = n.(Model)
	if m.job == nil || cmd == nil || !strings.Contains(plain(m), "updating web-dev-app") {
		t.Fatalf("job not started:\n%s", plain(m))
	}
	if n, _ = m.key(key("u")); !strings.Contains(plain(n.(Model)), "already updating") {
		t.Error("a second u must not start another")
	}
	n, _ = m.key(key("esc"))
	m = settle(n.(Model), cmd) // the command sees the cancelled context
	if out := plain(m); !strings.Contains(out, "stopped updating web-dev-app") || m.job != nil {
		t.Errorf("after esc:\n%s", out)
	}
}

func TestJobReportsCancel(t *testing.T) {
	m := New(createStore(), sbx.Fake{})
	cmd := m.startJob("updating", "x", func(context.Context) error { return nil })
	m.job.cancel()
	// The work ignored the context, but the result is reported as cancelled.
	if msg := cmd().(tea.BatchMsg)[0]().(doneMsg); !errors.Is(msg.err, context.Canceled) {
		t.Errorf("err = %v", msg.err)
	}
}
