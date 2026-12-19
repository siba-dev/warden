package sbx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fixtures parses the sbx-* test data: one sandbox built from sbx/claude and a local example-kit.
func fixtures(t *testing.T) (Inspect, []Template) {
	t.Helper()
	in, err := parseInspect(readTestdata(t, "sbx-inspect.json"))
	if err != nil {
		t.Fatal(err)
	}
	ts, err := parseTemplates(readTestdata(t, "sbx-template-ls.json"))
	if err != nil {
		t.Fatal(err)
	}
	return in, ts
}

func digestOf(t *testing.T, ts []Template, tag string) string {
	t.Helper()
	for _, x := range ts {
		if x.Tag == tag {
			return x.Digest
		}
	}
	t.Fatalf("no template %s", tag)
	return ""
}

func TestParseInspect(t *testing.T) {
	in, ts := fixtures(t)
	if in.Name != "warden-try" || in.Image != "sandbox-kit-assembled:0b93ad1254685ade" ||
		len(in.Kits) != 2 || !strings.HasSuffix(in.Kits[1], "/example-kit") || len(in.Workspaces) != 1 {
		t.Errorf("inspect = %+v", in)
	}
	if len(ts) != 7 || ts[0].Repository != "docker.io/library/sandbox-kit-assembled" || !strings.HasPrefix(ts[0].Digest, "sha256:") {
		t.Errorf("templates = %+v", ts)
	}
	if _, err := parseInspect([]byte("{nope")); err == nil {
		t.Error("garbage inspect should error")
	}
	if ts, err := parseTemplates([]byte("\n")); err != nil || ts != nil {
		t.Errorf("empty template ls = %v, %v", ts, err)
	}
	if _, err := parseTemplates([]byte("{}")); err == nil {
		t.Error("an object is not a template list")
	}
}

func TestParseKitImage(t *testing.T) {
	local, err := parseKitImage(readTestdata(t, "sbx-kit-inspect-local.json"))
	if err != nil || local.Image != "sbx-kit-src:example-kit-9eb78e1eae6a" || local.Digest != "" || !local.Local() {
		t.Errorf("local = %+v, %v", local, err)
	}
	reg, err := parseKitImage(readTestdata(t, "sbx-kit-inspect-registry.json"))
	if err != nil || reg.Local() || !strings.HasPrefix(reg.Digest, "sha256:cf5c") {
		t.Errorf("registry = %+v, %v", reg, err)
	}
	if k, err := parseKitImage([]byte(`{"sandbox":{"image":"docker.io/sbx/claude:latest"}}`)); err != nil || k.Digest != "" {
		t.Errorf("unpinned = %+v, %v", k, err)
	}
	if _, err := parseKitImage([]byte("[")); err == nil {
		t.Error("garbage should error")
	}
}

func TestAppliedKits(t *testing.T) {
	in, ts := fixtures(t)
	got, err := AppliedKits(in, ts)
	if err != nil {
		t.Fatal(err)
	}
	want := []AppliedKit{
		{Index: 0, Digest: digestOf(t, ts, "0b93ad1254685ade-kit-0")},
		{Index: 1, Digest: digestOf(t, ts, "0b93ad1254685ade-kit-1"),
			SourceTags: []string{"example-kit-1b7d02c3e9aa", "example-kit-9eb78e1eae6a"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if p := Pinned(in.Kits[0]); !strings.HasPrefix(p, "sha256:cf5c") || len(p) != 71 {
		t.Errorf("pinned = %q", p)
	}
	// A registry kit's -kit-N image is the pinned image itself.
	if got[0].Digest != Pinned(in.Kits[0]) {
		t.Errorf("kit-0 digest %s, pinned %s", got[0].Digest, Pinned(in.Kits[0]))
	}
	if p := Pinned(in.Kits[1]); p != "" {
		t.Errorf("a local kit is not pinned: %q", p)
	}
}

// sbx v0.56.0 (macOS) lists a local kit by its name, not its path; the trace does not depend on it.
func TestAppliedKitsWithName(t *testing.T) {
	in, ts := fixtures(t)
	in.Kits[1] = "example-kit"
	got, err := AppliedKits(in, ts)
	if err != nil || len(got[1].SourceTags) != 2 {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestAppliedKitsUntraceable(t *testing.T) {
	in, ts := fixtures(t)
	for name, mod := range map[string]func(*Inspect, *[]Template){
		"not assembled":   func(i *Inspect, _ *[]Template) { i.Image = "ubuntu:24.04" },
		"no tag":          func(i *Inspect, _ *[]Template) { i.Image = "sandbox-kit-assembled" },
		"no kit images":   func(_ *Inspect, t *[]Template) { *t = (*t)[:1] },
		"kit-0 missing":   func(_ *Inspect, t *[]Template) { *t = append((*t)[:2:2], (*t)[3:]...) },
		"count differs":   func(i *Inspect, _ *[]Template) { i.Kits = i.Kits[:1] },
		"renamed by sbx":  func(i *Inspect, _ *[]Template) { i.Image = "sbx-assembled:0b93ad1254685ade" },
		"no template ls":  func(_ *Inspect, t *[]Template) { *t = nil },
		"other sandboxes": func(i *Inspect, _ *[]Template) { i.Image = "sandbox-kit-assembled:0000000000000000" },
	} {
		i, tt := in, append([]Template(nil), ts...)
		i.Kits = append([]string(nil), in.Kits...)
		mod(&i, &tt)
		if _, err := AppliedKits(i, tt); !errors.Is(err, ErrUntraceable) {
			t.Errorf("%s: err = %v, want ErrUntraceable", name, err)
		}
	}
}

func TestCurrentDigest(t *testing.T) {
	in, ts := fixtures(t)
	applied, _ := AppliedKits(in, ts)
	kit1 := applied[1].Digest

	for _, c := range []struct {
		name, image string
		want        string
		ok          bool
	}{
		{"unchanged", "sbx-kit-src:example-kit-9eb78e1eae6a", kit1, true},
		{"new tag, same image", "sbx-kit-src:example-kit-1b7d02c3e9aa", kit1, true},
		{"edited", "sbx-kit-src:example-kit-e81f4c6d2b70", digestOf(t, ts, "example-kit-e81f4c6d2b70"), true},
		{"not built yet", "sbx-kit-src:example-kit-ffffffffffff", "", false},
		{"with a registry host", "docker.io/library/sbx-kit-src:example-kit-9eb78e1eae6a", kit1, true},
	} {
		got, ok := CurrentDigest(KitImage{Image: c.image}, ts)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: got %q, %v; want %q, %v", c.name, got, ok, c.want, c.ok)
		}
	}

	reg := KitImage{Image: in.Kits[0], Digest: Pinned(in.Kits[0])}
	if got, ok := CurrentDigest(reg, ts); !ok || got != Pinned(in.Kits[0]) {
		t.Errorf("registry = %q, %v", got, ok)
	}
	if got, ok := CurrentDigest(KitImage{Image: "x:y"}, ts); ok || got != "" {
		t.Errorf("registry without digest = %q, %v", got, ok)
	}
}

func TestSplitImage(t *testing.T) {
	for in, want := range map[string][2]string{
		"sbx-kit-src:a-1":                       {"sbx-kit-src", "a-1"},
		"localhost:5000/x/sbx-kit-src:a-1":      {"sbx-kit-src", "a-1"},
		"localhost:5000/x/sbx-kit-src":          {"sbx-kit-src", ""},
		"sandbox-kit-assembled":                 {"sandbox-kit-assembled", ""},
		"r/sbx-kit-src:t@sha256:" + "abc":       {"sbx-kit-src", "t"},
		"docker.io/library/sbx-kit-src:example": {"sbx-kit-src", "example"},
	} {
		if r, tag := splitImage(in); r != want[0] || tag != want[1] {
			t.Errorf("%s: %q %q, want %q", in, r, tag, want)
		}
	}
}

func TestFakeTrace(t *testing.T) {
	in, ts := fixtures(t)
	f := Fake{
		Inspected:    map[string]Inspect{in.Name: in},
		TemplateList: ts,
		KitImages:    map[string]KitImage{"/kits/example-kit": {Image: "sbx-kit-src:example-kit-9eb78e1eae6a"}},
	}
	ctx := context.Background()
	if got, err := f.Inspect(ctx, "warden-try"); err != nil || got.Image != in.Image {
		t.Errorf("Inspect = %+v, %v", got, err)
	}
	if _, err := f.Inspect(ctx, "nope"); err == nil {
		t.Error("an unknown sandbox should error")
	}
	if got, err := f.Templates(ctx); err != nil || len(got) != len(ts) {
		t.Errorf("Templates = %d, %v", len(got), err)
	}
	if got, err := f.KitImage(ctx, "/kits/example-kit"); err != nil || !got.Local() {
		t.Errorf("KitImage = %+v, %v", got, err)
	}
	if _, err := f.KitImage(ctx, "/kits/other"); err == nil {
		t.Error("an unknown kit should error")
	}
	f.Err = errors.New("not signed in")
	if _, err := f.Templates(ctx); err == nil {
		t.Error("Err should be returned")
	}
}

// Exec reports a missing sbx like List does.
func TestExecWithoutSbx(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	ctx := context.Background()
	if _, err := (Exec{}).Inspect(ctx, "x"); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("Inspect: %v", err)
	}
	if _, err := (Exec{}).Templates(ctx); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("Templates: %v", err)
	}
	if _, err := (Exec{}).KitImage(ctx, "sbx/claude"); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("KitImage: %v", err)
	}
}

func TestCreateArgs(t *testing.T) {
	spec := CreateSpec{Name: "web-dev-warden", Workload: "sbx/claude", Project: `C:\Users\me\my project`, Mixins: []string{"/kits/a b", "ghcr.io/org/k:1"}}
	want := []string{"create", "--name", "web-dev-warden", "sbx/claude", `C:\Users\me\my project`, "--kit", "/kits/a b", "--kit", "ghcr.io/org/k:1"}
	if got := spec.Args(); !reflect.DeepEqual(got, want) {
		t.Errorf("args = %q", got)
	}
	t.Setenv("PATH", t.TempDir())
	if err := (Exec{}).Create(context.Background(), spec); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("Create without sbx: %v", err)
	}
}

// sbx v0.57.0 does not assemble a sandbox that has only its workload kit: there are no -kit-N
// images, and the assembled image is the workload's image.
func TestAppliedKitsWorkloadOnly(t *testing.T) {
	in, err := parseInspect(readTestdata(t, "sbx-inspect-v057.json"))
	if err != nil {
		t.Fatal(err)
	}
	ts, err := parseTemplates(readTestdata(t, "sbx-template-ls-v057.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := []AppliedKit{{Index: 0, Digest: Pinned(in.Kits[0])}}
	if got, err := AppliedKits(in, ts); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}

	// Without image_digest, the digest comes from template ls.
	noDigest := in
	noDigest.ImageDigest = ""
	if got, err := AppliedKits(noDigest, ts); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("from template ls: got %+v, %v", got, err)
	}

	for name, mod := range map[string]func(*Inspect, *[]Template){
		"two kits":       func(i *Inspect, _ *[]Template) { i.Kits = append(i.Kits, "/k/example-kit") },
		"no digest":      func(i *Inspect, t *[]Template) { i.ImageDigest, *t = "", (*t)[1:] },
		"garbage digest": func(i *Inspect, t *[]Template) { i.ImageDigest, *t = "nope", (*t)[1:] },
		"not assembled":  func(i *Inspect, _ *[]Template) { i.Image = "docker.io/sbx/claude:latest" },
		"no kits at all": func(i *Inspect, _ *[]Template) { i.Kits = nil },
	} {
		i, tt := in, append([]Template(nil), ts...)
		i.Kits = append([]string(nil), in.Kits...)
		mod(&i, &tt)
		if _, err := AppliedKits(i, tt); !errors.Is(err, ErrUntraceable) {
			t.Errorf("%s: err = %v, want ErrUntraceable", name, err)
		}
	}
}
