package projects

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// isolate points the user config dir at a temp folder and returns warden's folder in it.
func isolate(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} { // whichever UserConfigDir reads on this OS
		t.Setenv(k, home)
	}
	dir, err := ConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSavedFormatKeepsVersion(t *testing.T) {
	dir := isolate(t)
	s, _ := Open()
	if err := s.Add("/x"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"version": 1`, `"projects": [`, `"/x"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("config.json missing %s:\n%s", want, b)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json.tmp")); !os.IsNotExist(err) {
		t.Error("temp file left behind")
	}
	again, _ := Open()
	if len(again.Dirs) != 1 || again.Dirs[0] != "/x" {
		t.Errorf("reload = %v", again.Dirs)
	}
}

func TestEmptyListIsAnArrayNotNull(t *testing.T) {
	dir := isolate(t)
	s, _ := Open()
	_ = s.Add("/x")
	_ = s.Remove("/x")
	b, _ := os.ReadFile(filepath.Join(dir, "config.json"))
	if !strings.Contains(string(b), `"projects": []`) {
		t.Errorf("empty list should be [], got:\n%s", b)
	}
}

func TestMigratesLegacyProjectsFile(t *testing.T) {
	dir := isolate(t)
	write(t, filepath.Join(dir, "projects.json"), `["/a","/b"]`)
	s, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Dirs) != 2 || s.Dirs[0] != "/a" {
		t.Fatalf("migrated = %v", s.Dirs)
	}
	if _, err := os.Stat(filepath.Join(dir, "projects.json")); !os.IsNotExist(err) {
		t.Error("legacy file should be removed after migrating")
	}
	again, err := Open()
	if err != nil || len(again.Dirs) != 2 {
		t.Fatalf("after migration reload = %v, %v", again.Dirs, err)
	}
}

func TestRejectsNewerVersionAndBrokenJSON(t *testing.T) {
	dir := isolate(t)
	write(t, filepath.Join(dir, "config.json"), `{"version": 99, "projects": []}`)
	if _, err := Open(); err == nil || !strings.Contains(err.Error(), "update warden") {
		t.Errorf("newer version: err = %v", err)
	}
	write(t, filepath.Join(dir, "config.json"), `{nope`)
	if _, err := Open(); err == nil || !strings.Contains(err.Error(), "config.json") {
		t.Errorf("broken json: err = %v", err)
	}
}

func TestAddThenReset(t *testing.T) {
	dir := isolate(t)
	s, _ := Open()
	if err := s.Add("/x"); err != nil {
		t.Fatal(err)
	}
	if err := Reset(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("config dir still there: %v", err)
	}
	if err := Reset(); err != nil { // already gone is fine
		t.Fatalf("second reset: %v", err)
	}
	if s2, _ := Open(); len(s2.Dirs) != 0 {
		t.Fatalf("projects survived reset: %v", s2.Dirs)
	}
}

func TestInMemoryStoreWritesNothing(t *testing.T) {
	wd, _ := os.Getwd()
	before, _ := os.ReadDir(wd)
	s := &Store{Dirs: []string{"/a"}}
	if err := s.Remove("/a"); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadDir(wd); len(after) != len(before) {
		t.Error("an in-memory store wrote a file")
	}
}
