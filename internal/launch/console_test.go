package launch

import (
	"bytes"
	"strings"
	"testing"

	"github.com/siba-dev/warden/internal/kitsync"
	"github.com/siba-dev/warden/internal/sbx"
	"github.com/siba-dev/warden/internal/theme"
)

func TestConsole(t *testing.T) {
	var out bytes.Buffer
	c := Console{T: theme.New(true), In: strings.NewReader("y\n"), Out: &out, Ask: true}
	c.Header(Plan{Dir: "/w/app", Spec: sbx.RunSpec{Name: "dev-app"}})
	c.Say("Checking…")
	st := kitsync.Status{State: kitsync.OutOfDate, Changes: []kitsync.Change{{Kind: kitsync.KitChanged, Kit: "py"}}}
	if !c.AskUpdate("dev-app", st, true) {
		t.Error("y should update")
	}
	got := out.String()
	for _, want := range []string{" run ", "dev-app  /w/app · profile", " Checking…", "is out of date", "will be stopped", "Update dev-app now? [y/N]"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}

	out.Reset()
	c.Ask = false
	if c.AskUpdate("dev-app", st, false) || !strings.Contains(out.String(), "Not asking without a terminal") {
		t.Errorf("without a terminal:\n%s", out.String())
	}
}
