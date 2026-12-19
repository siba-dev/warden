package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/siba-dev/warden/internal/sbx"
)

func TestJobLogLines(t *testing.T) {
	l := newJobLog()
	for _, s := range []string{"$ sbx create x\n", "pull", "ing 10%\rpulling 50%\rpulling 100%\r\n", "\x1b[31merror:\x1b[0m\tno\n", "half"} {
		_, _ = l.Write([]byte(s))
	}
	want := []string{"$ sbx create x", "pulling 100%", "error:    no", "half"}
	if got := l.snapshot(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q", got)
	}
}

func TestJobLogKeepsTheLastLines(t *testing.T) {
	l := newJobLog()
	for i := range maxLogLines + 5 {
		fmt.Fprintf(l, "line %d\n", i)
	}
	got := l.snapshot()
	if len(got) != maxLogLines || got[0] != "line 5" {
		t.Errorf("%d lines, first %q", len(got), got[0])
	}
}

func TestUpdateShowsTheSbxLog(t *testing.T) {
	w := newSyncWorld("stopped")
	w.fake.KitImages[pyKit] = sbx.KitImage{Image: "sbx-kit-src:py-e81f4c6d2b70"}
	w.fake.Output = "building py kit\nsandbox created\n"
	m := w.model()
	if m = press(t, m, "l"); m.logOpen || !strings.Contains(plain(m), "No sbx log yet") {
		t.Fatalf("l before any job:\n%s", plain(m))
	}
	n, cmd := press(t, m, "u").key(key("y"))
	m = n.(Model)
	if out := plain(m); !strings.Contains(out, "l shows sbx's output") || !strings.Contains(out, "sbx log") {
		t.Errorf("a running job offers the log:\n%s", out)
	}
	m = press(t, m, "l")
	if out := plain(m); !m.logOpen || !strings.Contains(out, "updating web-dev-app ◐ running") {
		t.Errorf("log while running:\n%s", out)
	}
	m = settle(m, cmd)
	out := plain(m)
	for _, want := range []string{"✓ updated", "$ sbx rm --force web-dev-app", "$ sbx create --name web-dev-app", "sandbox created"} {
		if !strings.Contains(out, want) {
			t.Errorf("log after the job lacks %q:\n%s", want, out)
		}
	}
	if m = press(t, m, "esc"); m.logOpen || m.job != nil {
		t.Errorf("esc closes the log:\n%s", plain(m))
	}
	if !strings.Contains(plain(m), "l  sbx log") {
		t.Errorf("the last log stays reachable:\n%s", plain(m))
	}
}

func TestFailedDeletePointsToTheLog(t *testing.T) {
	w := newSyncWorld("stopped")
	w.fake.RemoveErr = fmt.Errorf("the sandbox daemon is not running")
	w.fake.Output = "error: the sandbox daemon is not running\n"
	m := w.model()
	n, cmd := press(t, m, "x").key(key("y"))
	m = settle(n.(Model), cmd)
	if out := plain(m); !strings.Contains(out, "daemon is not running · l shows sbx's output") {
		t.Fatalf("status:\n%s", out)
	}
	if out := plain(press(t, m, "l")); !strings.Contains(out, "removing web-dev-app ✕ failed") || !strings.Contains(out, "error: the sandbox daemon") {
		t.Errorf("log:\n%s", out)
	}
}

func TestLogScrolls(t *testing.T) {
	m := New(createStore(), sbx.Fake{})
	m.w, m.h = 80, 20
	m.log = newJobLog()
	for i := range 100 {
		fmt.Fprintf(m.log, "line %03d\n", i)
	}
	m = press(t, m, "l")
	if out := plain(m); !strings.Contains(out, "line 099") || strings.Contains(out, "line 000") {
		t.Errorf("follows the end:\n%s", out)
	}
	if out := plain(press(t, m, "g")); !strings.Contains(out, "line 000") || strings.Contains(out, "line 099") || !strings.Contains(out, "scrolled back") {
		t.Errorf("g goes to the start:\n%s", out)
	}
	if out := plain(press(t, m, "g", "down", "G")); !strings.Contains(out, "line 099") {
		t.Errorf("G goes to the end:\n%s", out)
	}
	if m = press(t, m, "g", "down"); m.logBack != 100-logHeight(20-chrome)-1 {
		t.Errorf("down after g: logBack %d", m.logBack)
	}
}
