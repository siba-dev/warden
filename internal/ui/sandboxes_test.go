package ui

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/siba-dev/warden/internal/projects"
	"github.com/siba-dev/warden/internal/sbx"
)

var ansi = regexp.MustCompile(`\x1b\[[0-9;:]*[A-Za-z]`)

func plain(m Model) string { return ansi.ReplaceAllString(m.View().Content, "") }

func newModel(c sbx.Client) Model {
	return New(&projects.Store{Dirs: []string{"/work/app", "/work/other"}}, c)
}

func TestFetchMatchesSandboxesToProjects(t *testing.T) {
	fake := sbx.Fake{Sandboxes: []sbx.Sandbox{
		{ID: "1", Name: "claude-app", Agent: "claude", Status: "running", Workspaces: []string{"/work/app"}},
		{ID: "2", Name: "old-app", Agent: "claude", Status: "stopped", Workspaces: []string{"/work/app"}},
	}}
	m := newModel(fake)
	if out := plain(m); !strings.Contains(out, "Loading") {
		t.Errorf("before the first result the pane should say Loading:\n%s", out)
	}
	msg := m.fetch()() // what the background command would deliver
	next, _ := m.Update(msg)
	out := plain(next.(Model))
	for _, want := range []string{"Sandboxes", "● claude-app", "running · claude", "○ old-app", "stopped"} {
		if !strings.Contains(out, want) {
			t.Errorf("details missing %q:\n%s", want, out)
		}
	}

	moved, _ := next.(Model).key(tea.KeyPressMsg{Code: tea.KeyDown}) // second project has none
	if out := plain(moved.(Model)); !strings.Contains(out, "None use this directory") || strings.Contains(out, "claude-app") {
		t.Errorf("other project should show none:\n%s", out)
	}
}

func TestSbxFailureIsShownNotFatal(t *testing.T) {
	m := newModel(sbx.Fake{Err: errors.New("not signed in to Docker · try: sbx login")})
	next, _ := m.Update(m.fetch()())
	out := plain(next.(Model))
	if !strings.Contains(out, "not signed in to Docker") || !strings.Contains(out, "Press r to retry") {
		t.Errorf("error not shown:\n%s", out)
	}
}

func TestRefreshKeyAndNoOverlap(t *testing.T) {
	m := newModel(sbx.Fake{})
	m.fetching = false
	r, cmd := m.key(tea.KeyPressMsg{Code: 'r'})
	if cmd == nil || !r.(Model).fetching {
		t.Fatal("r should start a fetch")
	}
	if _, cmd := r.(Model).key(tea.KeyPressMsg{Code: 'r'}); cmd != nil {
		t.Error("r while a fetch is running must not start another")
	}
	if cmd := New(&projects.Store{}, nil).Init(); cmd == nil {
		t.Error("Init should still request the background colour without a client")
	}
}

func TestNoClientSaysSoAndNeverFetches(t *testing.T) {
	m := New(&projects.Store{Dirs: []string{"/a"}}, nil)
	if out := plain(m); !strings.Contains(out, "sbx is not connected") {
		t.Errorf("nil client:\n%s", out)
	}
	if cmd := m.refresh(); cmd != nil {
		t.Error("nil client must not fetch")
	}
}

func TestExtraWorkspaceSandboxIsHidden(t *testing.T) {
	fake := sbx.Fake{Sandboxes: []sbx.Sandbox{
		{ID: "1", Name: "test", Agent: "claude", Status: "running", Workspaces: []string{"/work/other", "/work/app"}},
	}}
	m := newModel(fake) // selected project is /work/app, which is only the sandbox's second workspace
	next, _ := m.Update(m.fetch()())
	if out := plain(next.(Model)); strings.Contains(out, "test") || !strings.Contains(out, "None use this directory") {
		t.Errorf("a sandbox must show only under its first workspace:\n%s", out)
	}
}
