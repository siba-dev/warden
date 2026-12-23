package kitsync

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/sbx"
)

// scenarioEnv names a scenario directory. With it, the test binary answers as sbx did there.
const scenarioEnv = "WARDEN_SBX_SCENARIO"

func TestMain(m *testing.M) {
	if dir := os.Getenv(scenarioEnv); dir != "" {
		os.Exit(savedSbx(dir, os.Args[1:]))
	}
	os.Exit(m.Run())
}

// savedSbx prints the saved answer to a command, and fails for a command without one.
func savedSbx(dir string, args []string) int {
	var file string
	switch cmd := strings.Join(args, " "); {
	case cmd == "--no-input template ls --json":
		file = "template-ls.json"
	case len(args) == 4 && cmd == "--no-input inspect "+args[2]+" --json":
		file = "inspect.json"
	case len(args) == 5 && cmd == "--no-input kit inspect "+args[3]+" --json":
		file = "kit-inspect-" + kitFile(args[3]) + ".json"
	default:
		fmt.Fprintf(os.Stderr, "no saved answer for: sbx %s; run the sbx compatibility pipeline\n", cmd)
		return 1
	}
	b, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	_, _ = os.Stdout.Write(b)
	return 0
}

// TestScenarios runs the sync check on what every supported sbx version really answered, saved by
// the sbx compatibility pipeline (testdata/README.md).
func TestScenarios(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the saved answers have Linux paths")
	}
	files, err := filepath.Glob("testdata/sbx-*/*/scenario.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no scenarios: %v", err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(self, filepath.Join(bin, "sbx")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for _, file := range files {
		dir := filepath.Dir(file)
		name, _ := filepath.Rel("testdata", dir)
		t.Run(filepath.ToSlash(name), func(t *testing.T) {
			b, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var sc scenario
			if err := json.Unmarshal(b, &sc); err != nil {
				t.Fatal(err)
			}
			// Go reuses a test result while the files the test itself read are unchanged. The answers
			// are read by savedSbx, another process, so look at them here too.
			answers, _ := filepath.Glob(filepath.Join(dir, "*.json"))
			for _, f := range answers {
				if _, err := os.Stat(f); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv(scenarioEnv, dir)
			st := Gather(context.Background(), sbx.Exec{}, "saved", config.Profile{Workload: sc.Workload, Mixins: sc.Mixins})
			var changes []string
			for _, c := range st.Changes {
				changes = append(changes, c.String())
			}
			if st.State.String() != sc.State || !reflect.DeepEqual(changes, sc.Changes) {
				t.Errorf("%v %v %s, want %s %v", st.State, changes, st.Reason, sc.State, sc.Changes)
			}
		})
	}
}
