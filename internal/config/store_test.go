package config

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
	for _, want := range []string{`"version": 2`, `"projects": [`, `"path": "/x"`} {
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

func TestAssignProfile(t *testing.T) {
	dir := isolate(t)
	s, _ := Open()
	must(t, s.Add("/a"))
	must(t, s.Add("/b"))
	must(t, s.AddKit(Kit{ID: "sbx/claude", Kind: KindWorkload, Name: "Claude"}))
	must(t, s.AddProfile(Profile{Name: "Web dev", Workload: "sbx/claude"}))

	must(t, s.Assign("/a", "web DEV")) // stored with the profile's own spelling
	if got := s.ProfileOf("/a"); got != "Web dev" {
		t.Errorf("ProfileOf = %q", got)
	}
	if err := s.Assign("/a", "nope"); err == nil || s.ProfileOf("/a") != "Web dev" {
		t.Errorf("an unknown profile is refused and changes nothing: %v", err)
	}
	if err := s.Assign("/c", "Web dev"); err == nil {
		t.Error("only projects get a profile")
	}

	b, _ := os.ReadFile(filepath.Join(dir, "config.json"))
	if !strings.Contains(string(b), `"profile": "Web dev"`) {
		t.Errorf("profile not saved:\n%s", b)
	}
	again, _ := Open()
	if again.ProfileOf("/a") != "Web dev" || again.ProfileOf("/b") != "" {
		t.Errorf("reload = %v", again.Assigned)
	}

	// Removing the profile keeps the assignment, so the project can show "profile removed".
	must(t, again.RemoveProfile("Web dev"))
	if again.ProfileOf("/a") != "Web dev" {
		t.Error("assignment dropped with the profile")
	}
	must(t, again.Assign("/a", ""))
	if again.ProfileOf("/a") != "" {
		t.Error("clearing failed")
	}
	must(t, again.Assign("/b", "")) // clearing nothing is fine
	must(t, again.Remove("/a"))
	if _, ok := again.Assigned["/a"]; ok {
		t.Error("removing a project keeps its profile")
	}
}

func TestVersion2ProjectsLoad(t *testing.T) {
	dir := isolate(t)
	write(t, filepath.Join(dir, "config.json"), `{"version": 2, "projects": [{"path": "/a", "profile": "P"}, {"path": "/b"}]}`)
	s, err := Open()
	if err != nil || len(s.Dirs) != 2 || s.ProfileOf("/a") != "P" || s.ProfileOf("/b") != "" {
		t.Fatalf("loaded %+v, %v", s, err)
	}
}
