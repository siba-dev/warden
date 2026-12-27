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
// now, as "How the sync check works" in docs/architecture/overview.md describes. It relies on
// image names that sbx uses internally (sbx-kit-src, sandbox-kit-assembled:<id>-kit-N), checked on sbx v0.55.0,
// v0.56.0 and v0.57.0. A chain that cannot be followed is reported as ErrUntraceable, never as a change.

// ErrUntraceable means sbx's output does not have the shape the trace relies on, for example
// after an sbx upgrade renamed its internal images. Callers show the sandbox as "unknown".
var ErrUntraceable = errors.New("cannot trace the sandbox's kits")

// Inspect is the part of `sbx inspect NAME --json` warden reads.
type Inspect struct {
	Name string `json:"name"`
	// Image is the assembled image, for example sandbox-kit-assembled:137f2c08810d13b8.
	Image string `json:"image"`
	// ImageDigest is the assembled image's digest (sbx v0.57.0 and later; empty before).
	ImageDigest string `json:"image_digest"`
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
	// Digest is what a registry kit's reference resolves to now: the digest Image is pinned to,
	// the same one `sbx inspect` pins in Kits. Empty for a local kit.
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
	out, err := runLogged(ctx, cleanKitErr, "kit", "inspect", ref, "--json")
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

var digestRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// parseKitImage reads sandbox.image. For a registry kit sbx reports the reference its tag
// resolves to now, pinned by digest (docker.io/sbx/claude@sha256:...), and Digest is that digest.
func parseKitImage(b []byte) (KitImage, error) {
	var v struct {
		Sandbox struct {
			Image string `json:"image"`
		} `json:"sandbox"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return KitImage{}, fmt.Errorf("unexpected `sbx kit inspect` output: %w", err)
	}
	return KitImage{Image: v.Sandbox.Image, Digest: Pinned(v.Sandbox.Image)}, nil
}

// Pinned is the digest a reference is pinned to (ref@sha256:...), or "". `sbx inspect` pins a
// registry workload in Kits this way, but on sbx v0.55.0 lists a registry mixin unpinned.
func Pinned(ref string) string {
	if _, d, ok := strings.Cut(ref, "@"); ok && digestRe.MatchString(d) {
		return d
	}
	return ""
}

// AppliedKit is one kit a sandbox was built from: its -kit-N image.
type AppliedKit struct {
	Index int // N in -kit-N
	// Digest is the digest of the -kit-N image.
	Digest string
	// SourceTags are the sbx-kit-src tags with that digest, sorted; empty for a registry kit.
	// Several tags can share one built image when a change did not alter the build.
	SourceTags []string
}

// AppliedKits traces a sandbox to its kits: the -kit-0, -kit-1, ... images of its assembled
// image, with their digests and the local kit source tags that built them. The numbering does
// not follow Inspect.Kits: with sbx/claude, sbx/gitlab and a local kit listed in that order,
// sbx v0.55.0 built the local kit as -kit-1 and sbx/gitlab as -kit-2. So match kits to these
// images by digest, not by position.
// A sandbox with only a workload kit has no -kit-N images on sbx v0.57.0; its one kit is then the
// assembled image itself.
// It returns ErrUntraceable when the image is not an assembled one, when there are no -kit-N
// images (and not exactly one kit), when they are not numbered 0..n-1, or when their count differs from Inspect.Kits.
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
		// sbx v0.57.0 does not assemble a sandbox that has only its workload kit: the assembled
		// image is the workload's image under another tag, with no -kit-N images.
		d := assembledDigest(in, id, ts)
		if len(in.Kits) != 1 || d == "" {
			return nil, fmt.Errorf("%w: no %s-kit-N images", ErrUntraceable, in.Image)
		}
		kits = []AppliedKit{{Index: 0, Digest: d}}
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
		for _, t := range ts {
			if baseRepo(t.Repository) == srcRepo && t.Digest == kits[i].Digest && t.Digest != "" {
				kits[i].SourceTags = append(kits[i].SourceTags, t.Tag)
			}
		}
		sort.Strings(kits[i].SourceTags)
	}
	return kits, nil
}

// assembledDigest is the digest of the assembled image: `sbx inspect`'s image_digest, else the
// digest `template ls` lists for its tag.
func assembledDigest(in Inspect, id string, ts []Template) string {
	if digestRe.MatchString(in.ImageDigest) {
		return in.ImageDigest
	}
	for _, t := range ts {
		if baseRepo(t.Repository) == assembledRepo && t.Tag == id && digestRe.MatchString(t.Digest) {
			return t.Digest
		}
	}
	return ""
}

// CurrentDigest is the digest a kit builds to now, to compare with AppliedKit: for a local kit
// the digest of its sbx-kit-src image in ts, for a registry kit the digest its reference
// resolves to (a registry kit's -kit-N image has that digest too).
// ok is false when it is not known: a local kit whose current source has no built image yet
// (it changed), or a registry kit whose sandbox.image is not pinned (unknown). KitImage.Local
// tells the two apart.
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
