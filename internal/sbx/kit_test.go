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
	b, _ = os.ReadFile("testdata/inspect-agent.json") // kind: sandbox
	if k, err := parseKit(b); err != nil || k.Kind != "workload" || k.Name != "myagent" {
		t.Errorf("agent kit = %+v, %v", k, err)
	}
	if _, err := parseKit([]byte("{nope")); err == nil {
		t.Error("garbage should error")
	}
}

func TestNormKind(t *testing.T) {
	for in, want := range map[string]string{"sandbox": "workload", "agent": "workload", "workload": "workload", "mixin": "mixin", "set": "set"} {
		if got := normKind(in); got != want {
			t.Errorf("%s -> %s, want %s", in, got, want)
		}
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

	if r := CheckKit(ctx, c, mixin, "mixin"); !r.Verified || r.Err != nil || r.Info.Name != "m" {
		t.Errorf("mixin: %+v", r)
	}
	if r := CheckKit(ctx, c, agent, "workload"); !r.Verified || r.Err != nil {
		t.Errorf("workload (kind sandbox) as workload: %+v", r)
	}
	if r := CheckKit(ctx, c, agent, "mixin"); r.Err == nil || r.Err.Error() != "this is a workload kit, not a mixin" {
		t.Errorf("workload as mixin: %+v", r)
	}
	if r := CheckKit(ctx, c, mixin, "workload"); r.Err == nil || r.Err.Error() != "this is a mixin kit, not a workload" {
		t.Errorf("mixin as workload: %+v", r)
	}
	if r := CheckKit(ctx, c, broken, "mixin"); r.Err == nil || r.Verified {
		t.Errorf("broken: %+v", r)
	}
	if r := CheckKit(ctx, c, filepath.Join(dir, "gone"), "mixin"); r.Err == nil || !strings.Contains(r.Err.Error(), "does not exist") {
		t.Errorf("missing: %+v", r)
	}
	c.Kits["sbx/claude"] = KitInfo{Kind: "sandbox", Name: "claude"}
	c.Kits["git+https://github.com/org/kits.git#dir=py"] = KitInfo{Kind: "mixin"}
	if r := CheckKit(ctx, c, "sbx/claude", "workload"); !r.Verified || r.Source != KitOCI || r.Info.Name != "claude" {
		t.Errorf("registry workload: %+v", r)
	}
	if r := CheckKit(ctx, c, "sbx/claude", "mixin"); r.Err == nil || r.Verified {
		t.Errorf("registry workload as mixin: %+v", r)
	}
	if r := CheckKit(ctx, c, "git+https://github.com/org/kits.git#dir=py", "mixin"); !r.Verified || r.Source != KitGit {
		t.Errorf("git mixin: %+v", r)
	}
	if r := CheckKit(ctx, c, "ghcr.io/org/nope:1", "mixin"); r.Err == nil || r.Verified {
		t.Errorf("a registry kit sbx cannot load is rejected: %+v", r)
	}
	if r := CheckKit(ctx, noSbx{}, "sbx/claude", "workload"); r.Err != nil || r.Verified || r.Note == "" {
		t.Errorf("without sbx a registry kit is unverified, not rejected: %+v", r)
	}
	if r := CheckKit(ctx, noSbx{}, mixin, "mixin"); r.Err != nil || r.Verified || r.Note == "" {
		t.Errorf("without sbx a local kit is unverified, not rejected: %+v", r)
	}
}

type noSbx struct{ Fake }

func (noSbx) InspectKit(context.Context, string) (KitInfo, error) { return KitInfo{}, ErrNotInstalled }

// A kit sbx loads without reporting its type is accepted, but not verified.
func TestCheckKitWithoutKind(t *testing.T) {
	dir := t.TempDir()
	r := CheckKit(context.Background(), Fake{Kits: map[string]KitInfo{dir: {SchemaVersion: "3"}}}, dir, "mixin")
	if r.Err != nil || r.Verified || r.Note == "" {
		t.Errorf("got %+v", r)
	}
}

func TestFetchKit(t *testing.T) {
	ctx := context.Background()
	c := Fake{Kits: map[string]KitInfo{"org/kit:1": {Kind: "agent", Name: "kit", DisplayName: "My kit", Description: "d"}}}
	r := FetchKit(ctx, c, "org/kit:1")
	if r.Err != nil || r.Info.Kind != "workload" || r.Info.Title() != "My kit" || r.Info.Description != "d" || r.Verified {
		t.Errorf("FetchKit = %+v", r)
	}
	if r := FetchKit(ctx, noSbx{}, "org/kit:1"); r.Err != nil || r.Note == "" {
		t.Errorf("no sbx should be a note, not an error: %+v", r)
	}
	if r := FetchKit(ctx, c, "org/other:1"); r.Err == nil {
		t.Error("a kit sbx cannot load should be an error")
	}
	if (KitInfo{Name: "n"}).Title() != "n" {
		t.Error("Title should fall back to name")
	}
}

func TestFetchLocalKitReadsSpec(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	spec := "schemaVersion: \"3\"\nkind: workload\nname: my-agent\ndisplayName: My agent\n" +
		"description: >-\n  An agent with a long description\n  over two lines.\n"
	if err := os.WriteFile(filepath.Join(dir, "spec.yaml"), []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	// noSbx would only give a note: the spec file is read without sbx.
	r := FetchKit(ctx, noSbx{}, dir)
	if r.Err != nil || r.Note != "" || r.Source != KitLocal || r.Info.Kind != "workload" ||
		r.Info.Title() != "My agent" || r.Info.Description != "An agent with a long description over two lines." {
		t.Errorf("FetchKit = %+v", r)
	}

	yml := t.TempDir()
	os.WriteFile(filepath.Join(yml, "spec.yml"), []byte("kind: agent\nname: a\n"), 0o644)
	if r := FetchKit(ctx, noSbx{}, yml); r.Err != nil || r.Info.Kind != "workload" || r.Info.Name != "a" {
		t.Errorf("spec.yml: %+v", r)
	}

	bad := t.TempDir()
	os.WriteFile(filepath.Join(bad, "spec.yaml"), []byte("kind: [\n"), 0o644)
	if r := FetchKit(ctx, noSbx{}, bad); r.Err == nil {
		t.Error("a broken spec.yaml should be an error")
	}

	// Without a spec file, sbx is asked.
	if r := FetchKit(ctx, noSbx{}, t.TempDir()); r.Err != nil || r.Note == "" {
		t.Errorf("no spec file should fall back to sbx: %+v", r)
	}
	// Checking a kit still goes through sbx.
	if r := CheckKit(ctx, noSbx{}, dir, "workload"); r.Verified || r.Note == "" {
		t.Errorf("CheckKit should not trust the spec file: %+v", r)
	}
}
