package sbx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// This file traces a sandbox back to the kits it was built from, and a kit to what it builds to
// now, as docs/design/sandbox-sync.md describes. It relies on image names that sbx uses
// internally (sbx-kit-src, sandbox-kit-assembled:<id>-kit-N), checked on sbx v0.55.0 and
// v0.56.0. A chain that cannot be followed is reported as ErrUntraceable, never as a change.

// ErrUntraceable means sbx's output does not have the shape the trace relies on, for example
// after an sbx upgrade renamed its internal images. Callers show the sandbox as "unknown".
var ErrUntraceable = errors.New("cannot trace the sandbox's kits")

// Inspect is the part of `sbx inspect NAME --json` warden reads.
type Inspect struct {
	Name string `json:"name"`
	// Image is the assembled image, for example sandbox-kit-assembled:137f2c08810d13b8.
	Image string `json:"image"`
	// Kits are the sandbox's kits in the order of the -kit-N images. A registry kit is pinned by
	// digest (docker.io/sbx/claude@sha256:...); a local kit is its absolute path on sbx v0.55.0
	// and its kit name on v0.56.0.
	Kits       []string `json:"kits"`
	Workspaces []string `json:"workspaces"`
}

// Template is one image of `sbx template ls --json`.
type Template struct {
	Repository string `json:"repository"`
	Tag        string `json:"tag"`
	Digest     string `json:"digest"` // sha256:...
}

// KitImage is what `sbx kit inspect REF --json` (online) says a kit builds to now.
type KitImage struct {
	// Image is the kit's sandbox.image. For a local kit it is its content-addressed source image,
	// for example sbx-kit-src:example-kit-0425026fb446.
	Image string
	// Digest is what a registry kit's reference resolves to now, in the form `sbx inspect` pins.
	// Empty when the output holds no single digest.
	Digest string
}

// Local reports whether Image is a local kit's source image.
func (k KitImage) Local() bool {
	repo, _ := splitImage(k.Image)
	return repo == srcRepo
}

const (
	srcRepo       = "sbx-kit-src"
	assembledRepo = "sandbox-kit-assembled"
)

func (Exec) Inspect(ctx context.Context, name string) (Inspect, error) {
	out, err := run(ctx, cleanErr, "inspect", name, "--json")
	if err != nil {
		return Inspect{}, err
	}
	return parseInspect(out)
}

func (Exec) Templates(ctx context.Context) ([]Template, error) {
	out, err := run(ctx, cleanErr, "template", "ls", "--json")
	if err != nil {
		return nil, err
	}
	return parseTemplates(out)
}

// KitImage runs `sbx kit inspect` online: offline, sbx does not report sandbox.image. It needs
// the sbx daemon, and for a local kit it may build the kit's image.
func (Exec) KitImage(ctx context.Context, ref string) (KitImage, error) {
	out, err := run(ctx, cleanKitErr, "kit", "inspect", ref, "--json")
	if err != nil {
		return KitImage{}, err
	}
	return parseKitImage(out)
}

func parseInspect(b []byte) (Inspect, error) {
	var in Inspect
	if err := json.Unmarshal(b, &in); err != nil {
		return in, fmt.Errorf("unexpected `sbx inspect` output: %w", err)
	}
	return in, nil
}

func parseTemplates(b []byte) ([]Template, error) {
	if len(strings.TrimSpace(string(b))) == 0 {
		return nil, nil
	}
	var ts []Template
	if err := json.Unmarshal(b, &ts); err != nil {
		return nil, fmt.Errorf("unexpected `sbx template ls` output: %w", err)
	}
	return ts, nil
}

var digestRe = regexp.MustCompile(`sha256:[0-9a-f]{64}`)

// parseKitImage reads sandbox.image. Which field holds a registry kit's digest is not known yet
// (design doc, open question 5), so Digest is the one sha256 digest in the output, if there is
// exactly one; otherwise it stays empty and the kit cannot be compared.
func parseKitImage(b []byte) (KitImage, error) {
	var v struct {
		Sandbox struct {
			Image string `json:"image"`
		} `json:"sandbox"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return KitImage{}, fmt.Errorf("unexpected `sbx kit inspect` output: %w", err)
	}
	k := KitImage{Image: v.Sandbox.Image}
	seen := map[string]bool{}
	for _, d := range digestRe.FindAllString(string(b), -1) {
		seen[d] = true
	}
	if len(seen) == 1 {
		for d := range seen {
			k.Digest = d
		}
	}
	return k, nil
}

// AppliedKit is one kit a sandbox was built from: its -kit-N image.
type AppliedKit struct {
	Index int    // N in -kit-N, the kit's position
	Ref   string // Inspect.Kits[N]: a pinned registry reference, a path or a kit name; "" if missing
	// Digest is the digest of the -kit-N image.
	Digest string
	// SourceTags are the sbx-kit-src tags with that digest, sorted; empty for a registry kit.
	// Several tags can share one built image when a change did not alter the build.
	SourceTags []string
}

// Pinned is the digest a registry kit is pinned to in Ref, or "".
func (a AppliedKit) Pinned() string {
	if _, d, ok := strings.Cut(a.Ref, "@"); ok && digestRe.MatchString(d) {
		return d
	}
	return ""
}

// AppliedKits traces a sandbox to its kits: the -kit-0, -kit-1, ... images of its assembled
// image, in order, with their digests and the local kit source tags that built them.
// It returns ErrUntraceable when the image is not an assembled one, when there are no -kit-N
// images, when they are not numbered 0..n-1, or when their count differs from Inspect.Kits.
func AppliedKits(in Inspect, ts []Template) ([]AppliedKit, error) {
	repo, id := splitImage(in.Image)
	if repo != assembledRepo || id == "" {
		return nil, fmt.Errorf("%w: image %q is not an assembled kit image", ErrUntraceable, in.Image)
	}
	prefix := id + "-kit-"
	var kits []AppliedKit
	for _, t := range ts {
		if baseRepo(t.Repository) != assembledRepo || !strings.HasPrefix(t.Tag, prefix) {
			continue
		}
		n, err := strconv.Atoi(t.Tag[len(prefix):])
		if err != nil || n < 0 {
			continue
		}
		kits = append(kits, AppliedKit{Index: n, Digest: t.Digest})
	}
	if len(kits) == 0 {
		return nil, fmt.Errorf("%w: no %s-kit-N images", ErrUntraceable, in.Image)
	}
	sort.Slice(kits, func(i, j int) bool { return kits[i].Index < kits[j].Index })
	for i := range kits {
		if kits[i].Index != i {
			return nil, fmt.Errorf("%w: %s-kit-%d is missing", ErrUntraceable, in.Image, i)
		}
	}
	if len(in.Kits) != len(kits) {
		return nil, fmt.Errorf("%w: %d kits but %d kit images", ErrUntraceable, len(in.Kits), len(kits))
	}
	for i := range kits {
		kits[i].Ref = in.Kits[i]
		for _, t := range ts {
			if baseRepo(t.Repository) == srcRepo && t.Digest == kits[i].Digest && t.Digest != "" {
				kits[i].SourceTags = append(kits[i].SourceTags, t.Tag)
			}
		}
		sort.Strings(kits[i].SourceTags)
	}
	return kits, nil
}

// CurrentDigest is the digest a kit builds to now, to compare with AppliedKit: for a local kit
// the digest of its sbx-kit-src image in ts, for a registry kit the digest its reference
// resolves to (compare that with AppliedKit.Pinned). ok is false when it is not known: a local
// kit whose current source has no built image yet (it changed), or a registry kit without a
// digest in `kit inspect` (unknown). KitImage.Local tells the two apart.
func CurrentDigest(k KitImage, ts []Template) (digest string, ok bool) {
	if !k.Local() {
		return k.Digest, k.Digest != ""
	}
	_, tag := splitImage(k.Image)
	for _, t := range ts {
		if baseRepo(t.Repository) == srcRepo && t.Tag == tag && t.Digest != "" {
			return t.Digest, true
		}
	}
	return "", false
}

// splitImage splits repo:tag, ignoring a registry host and a digest; the repository is returned
// without its host and namespace, as baseRepo does.
func splitImage(image string) (repo, tag string) {
	image, _, _ = strings.Cut(image, "@")
	i := strings.LastIndex(image, ":")
	if i < 0 || strings.Contains(image[i:], "/") {
		return baseRepo(image), ""
	}
	return baseRepo(image[:i]), image[i+1:]
}

// baseRepo drops the host and namespace: docker.io/library/sbx-kit-src is sbx-kit-src.
func baseRepo(r string) string {
	return r[strings.LastIndex(r, "/")+1:]
}
