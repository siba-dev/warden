package sbx

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The test binary doubles as a fake `sbx` when WARDEN_FAKE_SBX is set: it answers
// `kit inspect` like sbx v0.55.0 does for a v3 source kit.
func TestMain(m *testing.M) {
	if mode := os.Getenv("WARDEN_FAKE_SBX"); mode != "" {
		os.Exit(fakeSbx(mode, os.Args[1:]))
	}
	os.Exit(m.Run())
}

func fakeSbx(mode string, args []string) int {
	offline := strings.Contains(strings.Join(args, " "), "--offline")
	switch {
	case offline:
		fmt.Fprint(os.Stderr, "\n  error: kit ./example-kit is a v3 source kit and this load path has no kit builder configured\n\n")
		return 1
	case mode == "daemon-down":
		fmt.Fprintln(os.Stderr, "error: the sandbox daemon is not running")
		return 1
	}
	fmt.Print(`{"schemaVersion":"3","kind":"mixin","displayName":"Example kit","version":"1.0.0",` +
		`"sandbox":{"image":"sbx-kit-src:example-kit-9eb78e1eae6a"}}`)
	return 0
}

// useFakeSbx puts a copy of the test binary on PATH as sbx.
func useFakeSbx(t *testing.T, mode string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	name := "sbx"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	b, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("WARDEN_FAKE_SBX", mode)
}

func TestInspectKitV3FallsBackToOnline(t *testing.T) {
	useFakeSbx(t, "ok")
	k, err := (Exec{}).InspectKit(context.Background(), "./example-kit")
	if err != nil || k.Kind != "mixin" || k.Name != "Example kit" || k.SchemaVersion != "3" {
		t.Errorf("got %+v, %v", k, err)
	}
}

func TestInspectKitV3OnlineFails(t *testing.T) {
	useFakeSbx(t, "daemon-down")
	_, err := (Exec{}).InspectKit(context.Background(), "./example-kit")
	if err == nil || !strings.Contains(err.Error(), "v3 kits are checked online") || !strings.Contains(err.Error(), "daemon is not running") {
		t.Errorf("err = %v", err)
	}
}
