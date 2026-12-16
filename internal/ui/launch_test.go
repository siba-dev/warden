package ui

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"testing"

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
	if !strings.Contains(plain(m), "enter run") {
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
	l := &launchCmd{c: m.sbx}
	l.plan.Spec = sbx.RunSpec{Name: "web-dev-app", Workload: "sbx/claude", Project: appDir}
	l.plan.Dir = appDir
	l.SetStdin(strings.NewReader(""))
	l.SetStdout(&out)
	l.SetStderr(&out)
	if err := l.Run(); err != nil {
		t.Fatal(err)
	}
	if len(ran) != 1 || ran[0].Name != "web-dev-app" || !strings.Contains(out.String(), "warden: Creating web-dev-app") {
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
