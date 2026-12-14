package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	py     = "/opt/kits/python"
	oci    = "ghcr.io/org/kit:1"
	claude = "sbx/claude"
	codex  = "sbx/codex"
)

// catalog is a store with two workloads and two mixins.
func catalog(t *testing.T) *Store {
	t.Helper()
	s := &Store{}
	must(t, s.AddKit(Kit{ID: claude, Kind: KindWorkload, Name: "Claude"}))
	must(t, s.AddKit(Kit{ID: py, Kind: KindMixin, Name: "Python"}))
	must(t, s.AddKit(Kit{ID: codex, Kind: KindWorkload, Name: "Codex"}))
	must(t, s.AddKit(Kit{ID: oci, Kind: KindMixin, Name: "Org"}))
	return s
}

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
	for _, want := range []string{`"version": 2,`, `"path": "/a"`, `"path": "/b"`, `"kits": []`, `"profiles": []`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("config.json missing %s:\n%s", want, b)
		}
	}
}

func TestKitsAndProfilesRoundTrip(t *testing.T) {
	isolate(t)
	s, _ := Open()
	must(t, s.AddKit(Kit{ID: claude, Kind: KindWorkload, Name: "Claude"}))
	must(t, s.AddKit(Kit{ID: py, Kind: KindMixin, Name: "Python", Description: "uv and ruff"}))
	must(t, s.AddKit(Kit{ID: oci, Kind: KindMixin, Name: "Org"}))
	must(t, s.AddProfile(Profile{Name: "Web dev", Description: "d", Workload: claude, Mixins: []string{oci, py}}))
	must(t, s.AddProfile(Profile{Name: "Bare", Workload: claude}))

	again, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(again.Kits, s.Kits) || len(again.Profiles) != 2 {
		t.Fatalf("reload kits=%v profiles=%v", again.Kits, again.Profiles)
	}
	p := again.Profiles[0]
	if p.Name != "Web dev" || p.Workload != claude || !slices.Equal(p.Mixins, []string{py, oci}) {
		t.Errorf("profile = %+v (mixins should follow catalog order)", p)
	}
	b, _ := os.ReadFile(filepath.Join(filepath.Dir(again.path), "config.json"))
	for _, want := range []string{`"kind": "workload"`, `"workload": "sbx/claude"`, `"mixins": []`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("config.json missing %s:\n%s", want, b)
		}
	}
}

func TestKitValidation(t *testing.T) {
	s := &Store{}
	must(t, s.AddKit(Kit{ID: py, Kind: KindMixin, Name: "Python"}))
	for name, k := range map[string]Kit{
		"duplicate id": {ID: py, Kind: KindMixin, Name: "Other"},
		"empty id":     {ID: "  ", Kind: KindMixin, Name: "x"},
		"empty name":   {ID: oci, Kind: KindMixin, Name: " "},
		"no kind":      {ID: oci, Name: "x"},
		"bad kind":     {ID: oci, Kind: "set", Name: "x"},
	} {
		if err := s.AddKit(k); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if len(s.Kits) != 1 {
		t.Fatalf("rejected kits were stored: %v", s.Kits)
	}
	must(t, s.UpdateKit(Kit{ID: py, Kind: KindWorkload, Name: " Python 3 ", Description: "new"}))
	if k, _ := s.Kit(py); k.Name != "Python 3" || k.Description != "new" || k.Kind != KindMixin {
		t.Errorf("update = %+v (the kind must not change)", k)
	}
	if err := s.UpdateKit(Kit{ID: "/nope", Name: "x"}); err == nil {
		t.Error("updating an unknown id should fail")
	}
	if err := s.UpdateKit(Kit{ID: py, Name: ""}); err == nil {
		t.Error("update to an empty name should fail")
	}
}

func TestProfileValidation(t *testing.T) {
	s := catalog(t)
	must(t, s.AddProfile(Profile{Name: "Web dev", Workload: claude}))
	for name, p := range map[string]Profile{
		"duplicate name":     {Name: "web DEV", Workload: codex},
		"empty name":         {Name: " ", Workload: claude},
		"no workload":        {Name: "x", Mixins: []string{py}},
		"mixin as workload":  {Name: "x", Workload: py},
		"workload as mixin":  {Name: "x", Workload: claude, Mixins: []string{codex}},
		"unknown workload":   {Name: "x", Workload: "sbx/nope"},
		"unknown mixin":      {Name: "x", Workload: claude, Mixins: []string{"/nope"}},
		"mixin listed twice": {Name: "x", Workload: claude, Mixins: []string{py, py}},
	} {
		if err := s.AddProfile(p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	must(t, s.UpdateProfile(Profile{Name: "WEB DEV", Workload: codex, Mixins: []string{py}}))
	p, ok := s.Profile("web dev")
	if !ok || p.Name != "Web dev" || p.Workload != codex || len(p.Mixins) != 1 {
		t.Errorf("update = %+v (the stored name keeps its spelling)", p)
	}
	must(t, s.RemoveProfile("WEB dev"))
	if len(s.Profiles) != 0 {
		t.Errorf("remove left %v", s.Profiles)
	}
}

func TestRemoveKitInUseIsRefused(t *testing.T) {
	s := catalog(t)
	must(t, s.AddProfile(Profile{Name: "Web dev", Workload: claude, Mixins: []string{py}}))
	must(t, s.AddProfile(Profile{Name: "Data", Workload: codex, Mixins: []string{py, oci}}))
	err := s.RemoveKit(py)
	if err == nil || !strings.Contains(err.Error(), "Web dev") || !strings.Contains(err.Error(), "Data") {
		t.Fatalf("mixin in use: err = %v", err)
	}
	if err := s.RemoveKit(claude); err == nil || !strings.Contains(err.Error(), "Web dev") {
		t.Fatalf("workload in use: err = %v", err)
	}
	if len(s.Kits) != 4 {
		t.Error("a refused kit was removed")
	}
	must(t, s.RemoveProfile("Data"))
	must(t, s.RemoveKit(oci))
	must(t, s.RemoveKit(codex))
	if _, ok := s.Kit(oci); ok {
		t.Error("unused kit not removed")
	}
}

func TestProfileWithMissingKitLoads(t *testing.T) {
	dir := isolate(t)
	write(t, filepath.Join(dir, "config.json"), `{"version": 1, "projects": [],
	  "kits": [{"id": "/k", "kind": "mixin", "name": "K", "description": ""}],
	  "profiles": [{"name": "P", "description": "", "workload": "sbx/gone", "mixins": ["/k", "/gone"]}]}`)
	s, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.MissingKits(s.Profiles[0]); !slices.Equal(got, []string{"sbx/gone", "/gone"}) {
		t.Errorf("missing = %v", got)
	}
}

func TestFailedSaveLeavesMemoryUnchanged(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	write(t, blocker, "x")
	s := &Store{path: filepath.Join(blocker, "config.json")} // a file where the folder should be
	if err := s.AddKit(Kit{ID: py, Kind: KindMixin, Name: "Python"}); err == nil {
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
