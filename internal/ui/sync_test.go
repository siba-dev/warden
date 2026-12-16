package ui

import (
	"reflect"
	"strings"
	"testing"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/sbx"
)

const (
	claudeDigest = "sha256:cf5c935feb40b054392a6ff5855e83250cf229a539cd5c1cb2618743ed2f2522"
	pyDigest     = "sha256:bfdf2bd945a28f1cb35997fe420ed23615b00819a20158cdc661cdf0b0a6f01a"
	newDigest    = "sha256:923e7a0e2f5e69d5dfa40a62a1bd7b6ee57e6bcd85c67c9b8431b36fff21c437"
)

// syncWorld is appDir with profile "Web dev" and its sandbox web-dev-app, built from sbx/claude
// and pyKit, both unchanged since. created and removed record what sbx was asked to do.
type syncWorld struct {
	store   *config.Store
	fake    sbx.Fake
	created []sbx.CreateSpec
	removed []string
}

func newSyncWorld(status string) *syncWorld {
	w := &syncWorld{store: createStore()}
	w.store.Assigned = map[string]string{appDir: "Web dev"}
	w.fake = sbx.Fake{
		Sandboxes: []sbx.Sandbox{{Name: "web-dev-app", Agent: "claude", Status: status, Workspaces: []string{appDir}}},
		Inspected: map[string]sbx.Inspect{"web-dev-app": {
			Name: "web-dev-app", Image: "sandbox-kit-assembled:0b93ad1254685ade",
			Kits: []string{"docker.io/sbx/claude@" + claudeDigest, pyKit},
		}},
		TemplateList: []sbx.Template{
			{Repository: "docker.io/library/sandbox-kit-assembled", Tag: "0b93ad1254685ade-kit-0", Digest: claudeDigest},
			{Repository: "docker.io/library/sandbox-kit-assembled", Tag: "0b93ad1254685ade-kit-1", Digest: pyDigest},
			{Repository: "docker.io/library/sbx-kit-src", Tag: "py-9eb78e1eae6a", Digest: pyDigest},
			{Repository: "docker.io/library/sbx-kit-src", Tag: "py-e81f4c6d2b70", Digest: newDigest},
		},
		KitImages: map[string]sbx.KitImage{
			"sbx/claude": {Image: "docker.io/sbx/claude@" + claudeDigest, Digest: claudeDigest},
			pyKit:        {Image: "sbx-kit-src:py-9eb78e1eae6a"},
		},
	}
	w.fake.Created, w.fake.Removed = &w.created, &w.removed
	return w
}

func (w *syncWorld) model() Model {
	m := New(w.store, w.fake)
	m.w = 120
	return loaded(m) // the first sbx ls also checks the selected project's sandbox
}

func TestSyncStatusInDetails(t *testing.T) {
	w := newSyncWorld("stopped")
	m := w.model()
	if out := plain(m); !strings.Contains(out, "○ web-dev-app stopped · ✓ in sync") {
		t.Fatalf("in sync:\n%s", out)
	}
	if out := plain(m); strings.Count(out, "web-dev-app") != 1 || strings.Contains(out, "Sandboxes") {
		t.Errorf("the profile's sandbox is listed once, and no other sandboxes section:\n%s", out)
	}
	if m = press(t, m, "u"); !strings.Contains(plain(m), "nothing to update") || m.ask != nil {
		t.Errorf("u on an in-sync sandbox:\n%s", plain(m))
	}

	// The kit is edited; r checks again.
	w.fake.KitImages[pyKit] = sbx.KitImage{Image: "sbx-kit-src:py-e81f4c6d2b70"}
	m.sbx = w.fake
	m = press(t, m, "r")
	if out := plain(m); !strings.Contains(out, "⟳ out of date · press u") || !strings.Contains(out, "py: changed") {
		t.Fatalf("out of date:\n%s", out)
	}
}

func TestUpdateRecreates(t *testing.T) {
	w := newSyncWorld("running")
	w.fake.KitImages[pyKit] = sbx.KitImage{Image: "sbx-kit-src:py-e81f4c6d2b70"}
	m := press(t, w.model(), "u")
	if m.ask == nil {
		t.Fatalf("u should ask:\n%s", plain(m))
	}
	out := plain(m)
	for _, want := range []string{"Update sandbox?", "Recreate web-dev-app", "py: changed", "outside the workspace is lost", "will be stopped"} {
		if !strings.Contains(out, want) {
			t.Errorf("dialog missing %q:\n%s", want, out)
		}
	}
	if m = press(t, m, "enter"); m.ask != nil || len(w.removed) != 0 {
		t.Fatal("enter starts on cancel")
	}
	m = press(t, m, "u", "y")
	want := []sbx.CreateSpec{{Name: "web-dev-app", Workload: "sbx/claude", Project: appDir, Mixins: []string{pyKit}}}
	if !reflect.DeepEqual(w.removed, []string{"web-dev-app"}) || !reflect.DeepEqual(w.created, want) {
		t.Errorf("removed %v, created %+v", w.removed, w.created)
	}
	if !strings.Contains(plain(m), "✓ updated web-dev-app") {
		t.Errorf("result:\n%s", plain(m))
	}
}

func TestOtherSandboxesAreLeftAlone(t *testing.T) {
	w := newSyncWorld("stopped")
	w.fake.Sandboxes[0].Name = "claude-app" // made by hand, or from another profile
	m := w.model()
	if out := plain(m); !strings.Contains(out, "web-dev-app · not created · press enter to run") || !strings.Contains(out, "○ claude-app") || strings.Contains(out, "u  update") {
		t.Fatalf("other sandbox:\n%s", out)
	}
	m = press(t, m, "u")
	if m.ask != nil || !strings.Contains(plain(m), "no sandbox web-dev-app to update") {
		t.Errorf("u:\n%s", plain(m))
	}
	m = press(t, m, "x")
	if m.ask != nil || len(w.removed) != 0 {
		t.Error("x must not touch a sandbox of another name")
	}
}

// switchWorld adds a second profile, Bare, which is entry 2 in the chooser.
func switchWorld(status string) *syncWorld {
	w := newSyncWorld(status)
	w.store.Profiles = append(w.store.Profiles, config.Profile{Name: "Bare", Workload: "sbx/claude"})
	return w
}

func TestSwitchProfileAsksAboutTheOldSandbox(t *testing.T) {
	w := switchWorld("running")
	m := press(t, w.model(), "s", "down", "enter")
	if store(m).ProfileOf(appDir) != "Bare" {
		t.Fatalf("profile is %q", store(m).ProfileOf(appDir))
	}
	out := plain(m)
	for _, want := range []string{"Remove sandbox?", "Remove web-dev-app", "made from profile Web dev", "uses Bare now", "Keep", "will be stopped"} {
		if !strings.Contains(out, want) {
			t.Errorf("dialog missing %q:\n%s", want, out)
		}
	}
	m = press(t, m, "enter") // starts on Keep
	if m.ask != nil || len(w.removed) != 0 {
		t.Fatal("enter keeps it")
	}
	if out := plain(m); !strings.Contains(out, "bare-app · not created · press enter to run") {
		t.Errorf("after keep:\n%s", out)
	}

	// Switching back finds it again, and switching away once more can remove it.
	m = press(t, m, "s", "up", "enter")
	if m.ask != nil || !strings.Contains(plain(m), "web-dev-app running · ✓ in sync") {
		t.Fatalf("back to Web dev:\n%s", plain(m))
	}
	m = press(t, m, "s", "up", "enter", "y")
	if !reflect.DeepEqual(w.removed, []string{"web-dev-app"}) || store(m).ProfileOf(appDir) != "" {
		t.Errorf("removed %v, profile %q", w.removed, store(m).ProfileOf(appDir))
	}
}

func TestSwitchProfileWithoutSandboxDoesNotAsk(t *testing.T) {
	w := switchWorld("stopped")
	w.fake.Sandboxes = nil
	m := press(t, w.model(), "s", "down", "enter")
	if m.ask != nil {
		t.Errorf("nothing to remove:\n%s", plain(m))
	}
	m = press(t, m, "s", "enter") // same profile again
	if m.ask != nil {
		t.Error("no switch, no question")
	}
}

func TestBrokenKitStopsUpdateBeforeRemove(t *testing.T) {
	w := newSyncWorld("stopped")
	w.fake.KitImages[pyKit] = sbx.KitImage{Image: "sbx-kit-src:py-e81f4c6d2b70"}
	m := press(t, w.model(), "u")
	delete(w.fake.KitImages, pyKit) // breaks between the check and the confirm
	m.sbx = w.fake
	m = press(t, m, "y")
	if len(w.removed) != 0 || len(w.created) != 0 || !strings.Contains(plain(m), "kit "+pyKit) {
		t.Errorf("removed %v, created %v:\n%s", w.removed, w.created, plain(m))
	}
}

func TestDeleteSandbox(t *testing.T) {
	w := newSyncWorld("running")
	m := press(t, w.model(), "x")
	if out := plain(m); !strings.Contains(out, "Remove sandbox?") || !strings.Contains(out, "will be stopped") {
		t.Fatalf("dialog:\n%s", out)
	}
	m = press(t, m, "n")
	if m.ask != nil || len(w.removed) != 0 {
		t.Fatal("n keeps it")
	}
	m = press(t, m, "x", "right", "enter")
	if !reflect.DeepEqual(w.removed, []string{"web-dev-app"}) || !strings.Contains(plain(m), "✓ removed web-dev-app") {
		t.Errorf("removed %v:\n%s", w.removed, plain(m))
	}
	if len(store(m).Dirs) != 2 {
		t.Error("x must not remove the project")
	}
}

func TestStatusUnknownAndRemovedProfile(t *testing.T) {
	w := newSyncWorld("stopped")
	w.fake.Inspected = nil
	if out := plain(w.model()); !strings.Contains(out, "? status unknown") || !strings.Contains(out, "sbx inspect") {
		t.Errorf("unknown:\n%s", out)
	}
	w = newSyncWorld("stopped")
	w.store.Assigned[appDir] = "Gone"
	m := press(t, w.model(), "u")
	if out := plain(m); !strings.Contains(out, "◐ removed") || !strings.Contains(out, "was removed") || m.ask != nil {
		t.Errorf("removed profile:\n%s", out)
	}
}

func store(m Model) *config.Store { return m.store }

func TestUpdateKeyOnlyWhenOutOfDate(t *testing.T) {
	w := newSyncWorld("stopped")
	m := w.model()
	if out := plain(m); strings.Contains(out, "u  update") || !strings.Contains(out, "x  delete") {
		t.Errorf("in sync: no u hint:\n%s", out)
	}
	w.fake.KitImages[pyKit] = sbx.KitImage{Image: "sbx-kit-src:py-e81f4c6d2b70"}
	m.sbx = w.fake
	if out := plain(press(t, m, "r")); !strings.Contains(out, "u  update") {
		t.Errorf("out of date: u hint:\n%s", out)
	}
}
