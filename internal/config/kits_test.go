package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	py  = "/opt/kits/python"
	oci = "ghcr.io/org/kit:1"
)

func TestOldConfigLoadsWithEmptyKitsAndProfiles(t *testing.T) {
	dir := isolate(t)
	write(t, filepath.Join(dir, "config.json"), `{"version": 1, "projects": ["/a"]}`)
	s, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Dirs) != 1 || len(s.Kits) != 0 || len(s.Profiles) != 0 {
		t.Fatalf("loaded %+v", s)
	}
	if err := s.Add("/b"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "config.json"))
	for _, want := range []string{`"version": 1,`, `"kits": []`, `"profiles": []`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("config.json missing %s:\n%s", want, b)
		}
	}
}

func TestKitsAndProfilesRoundTrip(t *testing.T) {
	isolate(t)
	s, _ := Open()
	must(t, s.AddKit(Kit{ID: py, Name: "Python", Description: "uv and ruff"}))
	must(t, s.AddKit(Kit{ID: oci, Name: "Org"}))
	must(t, s.AddProfile(Profile{Name: "Web dev", Description: "d", Agent: "claude", Kits: []string{oci, py}}))
	must(t, s.AddProfile(Profile{Name: "Bare", Agent: "shell"}))

	again, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(again.Kits, s.Kits) || len(again.Profiles) != 2 {
		t.Fatalf("reload kits=%v profiles=%v", again.Kits, again.Profiles)
	}
	p := again.Profiles[0]
	if p.Name != "Web dev" || p.Agent != "claude" || !slices.Equal(p.Kits, []string{py, oci}) {
		t.Errorf("profile = %+v (kits should follow catalog order)", p)
	}
	b, _ := os.ReadFile(filepath.Join(filepath.Dir(again.path), "config.json"))
	if !strings.Contains(string(b), `"kits": []`) {
		t.Errorf("a profile without kits should save kits as []:\n%s", b)
	}
}

func TestKitValidation(t *testing.T) {
	s := &Store{}
	must(t, s.AddKit(Kit{ID: py, Name: "Python"}))
	for name, k := range map[string]Kit{
		"duplicate id": {ID: py, Name: "Other"},
		"empty id":     {ID: "  ", Name: "x"},
		"empty name":   {ID: oci, Name: " "},
	} {
		if err := s.AddKit(k); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if len(s.Kits) != 1 {
		t.Fatalf("rejected kits were stored: %v", s.Kits)
	}
	must(t, s.UpdateKit(Kit{ID: py, Name: " Python 3 ", Description: "new"}))
	if k, _ := s.Kit(py); k.Name != "Python 3" || k.Description != "new" {
		t.Errorf("update = %+v", k)
	}
	if err := s.UpdateKit(Kit{ID: "/nope", Name: "x"}); err == nil {
		t.Error("updating an unknown id should fail")
	}
	if err := s.UpdateKit(Kit{ID: py, Name: ""}); err == nil {
		t.Error("update to an empty name should fail")
	}
}

func TestProfileValidation(t *testing.T) {
	s := &Store{}
	must(t, s.AddKit(Kit{ID: py, Name: "Python"}))
	must(t, s.AddProfile(Profile{Name: "Web dev", Agent: "claude"}))
	for name, p := range map[string]Profile{
		"duplicate name":   {Name: "web DEV", Agent: "codex"},
		"empty name":       {Name: " ", Agent: "claude"},
		"unknown agent":    {Name: "x", Agent: "gpt"},
		"unknown kit":      {Name: "x", Agent: "claude", Kits: []string{"/nope"}},
		"kit listed twice": {Name: "x", Agent: "claude", Kits: []string{py, py}},
	} {
		if err := s.AddProfile(p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	must(t, s.UpdateProfile(Profile{Name: "WEB DEV", Agent: "codex", Kits: []string{py}}))
	p, ok := s.Profile("web dev")
	if !ok || p.Name != "Web dev" || p.Agent != "codex" || len(p.Kits) != 1 {
		t.Errorf("update = %+v (the stored name keeps its spelling)", p)
	}
	must(t, s.RemoveProfile("WEB dev"))
	if len(s.Profiles) != 0 {
		t.Errorf("remove left %v", s.Profiles)
	}
}

func TestRemoveKitInUseIsRefused(t *testing.T) {
	s := &Store{}
	must(t, s.AddKit(Kit{ID: py, Name: "Python"}))
	must(t, s.AddKit(Kit{ID: oci, Name: "Org"}))
	must(t, s.AddProfile(Profile{Name: "Web dev", Agent: "claude", Kits: []string{py}}))
	must(t, s.AddProfile(Profile{Name: "Data", Agent: "codex", Kits: []string{py, oci}}))
	err := s.RemoveKit(py)
	if err == nil || !strings.Contains(err.Error(), "Web dev") || !strings.Contains(err.Error(), "Data") {
		t.Fatalf("err = %v", err)
	}
	if len(s.Kits) != 2 {
		t.Error("refused kit was removed")
	}
	must(t, s.RemoveProfile("Data"))
	must(t, s.RemoveKit(oci))
	if _, ok := s.Kit(oci); ok {
		t.Error("unused kit not removed")
	}
}

func TestProfileWithMissingKitLoads(t *testing.T) {
	dir := isolate(t)
	write(t, filepath.Join(dir, "config.json"), `{"version": 1, "projects": [],
	  "kits": [{"id": "/k", "name": "K", "description": ""}],
	  "profiles": [{"name": "P", "description": "", "agent": "claude", "kits": ["/k", "/gone"]}]}`)
	s, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.MissingKits(s.Profiles[0]); !slices.Equal(got, []string{"/gone"}) {
		t.Errorf("missing = %v", got)
	}
}

func TestFailedSaveLeavesMemoryUnchanged(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	write(t, blocker, "x")
	s := &Store{path: filepath.Join(blocker, "config.json")} // a file where the folder should be
	if err := s.AddKit(Kit{ID: py, Name: "Python"}); err == nil {
		t.Fatal("save should fail")
	}
	if len(s.Kits) != 0 {
		t.Errorf("kit kept after failed save: %v", s.Kits)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
