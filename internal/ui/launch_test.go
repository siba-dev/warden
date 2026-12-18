package ui

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/siba-dev/warden/internal/sbx"
)

func TestEnterLaunchesTheProjectsSandbox(t *testing.T) {
	store := createStore()
	m := loaded(New(store, sbx.Fake{KitImages: okKits()}))

	m2, cmd := m.key(key("enter"))
	if out := plain(m2.(Model)); cmd != nil || !strings.Contains(out, "has no profile") || m2.(Model).picker != nil {
		t.Fatalf("enter without a profile should say so, not open the chooser:\n%s", out)
	}
	if err := store.Assign(appDir, "Web dev"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plain(m), "enter  run") {
		t.Errorf("key help should offer enter:\n%s", plain(m))
	}
	if _, cmd = m.key(key("enter")); cmd == nil {
		t.Fatal("enter with a profile should hand the terminal over")
	}
}

func TestLaunchCmdRunsSbxRun(t *testing.T) {
	store := createStore()
	_ = store.Assign(appDir, "Web dev")
	var ran []sbx.RunSpec
	m := New(store, sbx.Fake{KitImages: okKits(), Ran: &ran})
	m.cursor = 0
	var out bytes.Buffer
	l := &launchCmd{c: m.sbx, th: m.th}
	l.plan.Spec = sbx.RunSpec{Name: "web-dev-app", Workload: "sbx/claude", Project: appDir}
	l.plan.Dir = appDir
	l.SetStdin(strings.NewReader(""))
	l.SetStdout(&out)
	l.SetStderr(&out)
	if err := l.Run(); err != nil {
		t.Fatal(err)
	}
	if len(ran) != 1 || ran[0].Name != "web-dev-app" || !strings.Contains(out.String(), " run ") || !strings.Contains(out.String(), " Creating web-dev-app") {
		t.Errorf("ran %+v, said %q", ran, out.String())
	}
}

func TestBackFromLaunch(t *testing.T) {
	m := loaded(New(createStore(), sbx.Fake{}))
	for _, c := range []struct {
		err  error
		want string
	}{
		{nil, "✓ back from web-dev-app"},
		{&exec.ExitError{}, "the agent exited with status"},
		{errors.New("kit /kits/py: gone"), "✕ web-dev-app: kit /kits/py: gone"},
	} {
		got, _ := m.Update(launchedMsg{"web-dev-app", c.err})
		if out := plain(got.(Model)); !strings.Contains(out, c.want) {
			t.Errorf("%v: want %q in\n%s", c.err, c.want, out)
		}
	}
}

// captureExec makes m record the launch it would hand the terminal to, instead of doing it.
func captureExec(m *Model, got **launchCmd) {
	m.exec = func(c tea.ExecCommand, _ tea.ExecCallback) tea.Cmd {
		*got = c.(*launchCmd)
		return func() tea.Msg { return nil }
	}
}

func TestEnterAsksToUpdateAnOutOfDateSandbox(t *testing.T) {
	w := newSyncWorld("running")
	w.fake.KitImages[pyKit] = sbx.KitImage{Image: "sbx-kit-src:py-e81f4c6d2b70"}
	for _, c := range []struct {
		key      string
		run      bool
		recreate bool
	}{
		{"y", true, true},
		{"n", true, false},
		{"enter", true, false}, // starts on "Run as it is"
		{"esc", false, false},
	} {
		m := w.model()
		var got *launchCmd
		captureExec(&m, &got)
		m = press(t, m, "enter")
		out := plain(m)
		for _, want := range []string{"Update before running?", "web-dev-app is out of date", "py: changed", "Update and run", "Run as it is", "will be stopped"} {
			if !strings.Contains(out, want) {
				t.Fatalf("dialog missing %q:\n%s", want, out)
			}
		}
		m = press(t, m, c.key)
		if m.ask != nil || (got != nil) != c.run || (got != nil && (got.o.Recreate != c.recreate || got.o.Update != nil)) {
			t.Errorf("%s: ask %v, launch %+v", c.key, m.ask, got)
		}
	}
}

func TestEnterOnAnInSyncSandboxRunsWithoutAsking(t *testing.T) {
	m := newSyncWorld("stopped").model()
	var got *launchCmd
	captureExec(&m, &got)
	m = press(t, m, "enter")
	if m.ask != nil || got == nil || got.o.Recreate || got.o.Update != nil {
		t.Errorf("ask %v, launch %+v", m.ask, got)
	}
}

func TestEnterBeforeTheCheckAsksOnTheTerminal(t *testing.T) {
	w := newSyncWorld("stopped")
	w.fake.KitImages[pyKit] = sbx.KitImage{Image: "sbx-kit-src:py-e81f4c6d2b70"}
	var ran []sbx.RunSpec
	w.fake.Ran = &ran
	m := New(w.store, w.fake)
	m = settle(m, m.fetch()) // the sandbox list, but not the sync check yet
	m.syncs = nil
	var got *launchCmd
	captureExec(&m, &got)
	if m = press(t, m, "enter"); got == nil || got.o.Update == nil {
		t.Fatalf("launch %+v", got)
	}
	var out bytes.Buffer
	got.SetStdin(strings.NewReader("y\n"))
	got.SetStdout(&out)
	got.SetStderr(&out)
	if err := got.Run(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Update web-dev-app now? [y/N]") || len(ran) != 1 || ran[0].Exists || len(w.removed) != 1 {
		t.Errorf("ran %+v, removed %v, said:\n%s", ran, w.removed, out.String())
	}
}
