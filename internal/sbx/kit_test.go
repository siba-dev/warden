package sbx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNormalizeKitClassifies(t *testing.T) {
	for ref, want := range map[string]KitSource{
		"git+https://github.com/org/repo.git#ref=v1.0&dir=mixins/foo": KitGit,
		"git+ssh://git@github.com/org/repo.git":                       KitGit,
		"ghcr.io/org/kit:1":                                           KitOCI,
		"org/my-mixin:latest":                                         KitOCI,
		"localhost:5000/kits/py@sha256:" + strings.Repeat("a", 64):    KitOCI,
		"python":        KitOCI, // bare names are registry refs, as in sbx
		"./my-kit":      KitLocal,
		"../kits/x.zip": KitLocal,
		"~/kits/py":     KitLocal,
		"/opt/kits/py":  KitLocal,
	} {
		_, got, err := NormalizeKit("  " + ref + " ")
		if err != nil || got != want {
			t.Errorf("%s: got %v, %v; want %v", ref, got, err, want)
		}
	}
	for _, bad := range []string{"", "https://github.com/org/repo", "git+https:///nohost", "Has Space:1", "ghcr.io/Org/UPPER"} {
		if _, _, err := NormalizeKit(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestNormalizeKitMakesLocalPathsAbsolute(t *testing.T) {
	home, _ := os.UserHomeDir()
	wd, _ := os.Getwd()
	for ref, want := range map[string]string{
		"./my-kit":   filepath.Join(wd, "my-kit"),
		"../x.zip":   filepath.Join(filepath.Dir(wd), "x.zip"),
		"~/kits/py":  filepath.Join(home, "kits", "py"),
		"~":          home,
		"/a/b/../c/": filepath.Clean("/a/c"),
	} {
		got, _, err := NormalizeKit(ref)
		if runtime.GOOS == "windows" && ref == "/a/b/../c/" {
			continue // a rooted path without a drive gets the current drive on Windows
		}
		if err != nil || got != want {
			t.Errorf("%s: got %q, %v; want %q", ref, got, err, want)
		}
	}
	if runtime.GOOS == "windows" {
		if got, src, err := NormalizeKit(`C:\kits\py`); err != nil || src != KitLocal || got != `C:\kits\py` {
			t.Errorf("windows path: %q %v %v", got, src, err)
		}
	}
}

// The testdata files are real `sbx kit inspect --offline --format json` output from sbx v0.56.0
// (paths anonymised).
func TestParseRealKitInspect(t *testing.T) {
	b, _ := os.ReadFile("testdata/inspect-mixin.json")
	k, err := parseKit(b)
	if err != nil || k.Kind != "mixin" || k.Name != "py-tools" || k.Version != "1.0" || k.Description != "Python tooling" || k.SchemaVersion != "2" {
		t.Errorf("mixin = %+v, %v", k, err)
	}
	b, _ = os.ReadFile("testdata/inspect-agent.json")
	if k, err := parseKit(b); !errors.Is(err, ErrNotMixin) || k.Kind != "sandbox" {
		t.Errorf("agent kit = %+v, %v", k, err)
	}
	if _, err := parseKit([]byte("{nope")); err == nil {
		t.Error("garbage should error")
	}
}

func TestCleanKitErr(t *testing.T) {
	for file, want := range map[string]string{
		"testdata/inspect-missing.stderr": "kit path ./nope does not exist",
		"testdata/inspect-nospec.stderr":  "spec.yaml (or spec.yml) is required: open /home/me/kits/empty/spec.yml: no such file or directory",
	} {
		b, _ := os.ReadFile(file)
		if got := cleanKitErr(string(b), errors.New("exit 1")); got != want {
			t.Errorf("%s: got %q", file, got)
		}
	}
	// sbx also writes "Error:" with a capital E
	if got := cleanKitErr("Error: manifest: schemaVersion is required\n  try: sbx kit inspect --help\n", nil); got != "schemaVersion is required" {
		t.Errorf("got %q", got)
	}
}

func TestCheckKit(t *testing.T) {
	dir := t.TempDir()
	mixin, agent, broken := filepath.Join(dir, "m"), filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for _, d := range []string{mixin, agent, broken} {
		os.Mkdir(d, 0o755)
	}
	c := Fake{Kits: map[string]KitInfo{mixin: {Kind: "mixin", Name: "m"}, agent: {Kind: "sandbox"}}}
	ctx := context.Background()

	if r := CheckKit(ctx, c, mixin); !r.Verified || r.Err != nil || r.Info.Name != "m" {
		t.Errorf("mixin: %+v", r)
	}
	if r := CheckKit(ctx, c, agent); !errors.Is(r.Err, ErrNotMixin) {
		t.Errorf("agent kit: %+v", r)
	}
	if r := CheckKit(ctx, c, broken); r.Err == nil || r.Verified {
		t.Errorf("broken: %+v", r)
	}
	if r := CheckKit(ctx, c, filepath.Join(dir, "gone")); r.Err == nil || !strings.Contains(r.Err.Error(), "does not exist") {
		t.Errorf("missing: %+v", r)
	}
	if r := CheckKit(ctx, c, "ghcr.io/org/kit:1"); r.Err != nil || r.Verified || r.Note == "" || r.Source != KitOCI {
		t.Errorf("remote: %+v", r)
	}
	if r := CheckKit(ctx, noSbx{}, mixin); r.Err != nil || r.Verified || r.Note == "" {
		t.Errorf("without sbx a local kit is unverified, not rejected: %+v", r)
	}
}

type noSbx struct{ Fake }

func (noSbx) InspectKit(context.Context, string) (KitInfo, error) { return KitInfo{}, ErrNotInstalled }
