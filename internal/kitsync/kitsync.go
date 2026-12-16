// Package kitsync works out whether a sandbox still matches the profile it was created from, as
// docs/design/sandbox-sync.md describes. It is pure: the caller gathers what sbx reports
// (sbx.AppliedKits, `sbx kit inspect` per kit, `sbx template ls`) and passes it in.
package kitsync

import (
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/sbx"
)

// State is the sync state of one sandbox.
type State int

const (
	Unknown        State = iota // a chain warden cannot follow; never shown as out of date
	InSync                      // every kit builds to what the sandbox was built from
	OutOfDate                   // see Status.Changes
	ProfileRemoved              // the profile the sandbox was created from no longer exists
)

func (s State) String() string {
	return [...]string{"unknown", "in sync", "out of date", "profile removed"}[s]
}

// ChangeKind is one way a sandbox differs from its profile.
type ChangeKind int

const (
	KitChanged      ChangeKind = iota // the kit builds to another image now
	KitAdded                          // the profile has a mixin the sandbox lacks
	KitRemoved                        // the sandbox has a mixin the profile no longer has
	WorkloadChanged                   // the profile's workload is another kit
	KitsReordered                     // the same mixins, in another order
)

func (k ChangeKind) String() string {
	return [...]string{"changed", "added", "removed", "workload changed", "reordered"}[k]
}

// Change is one difference. Kit is the catalog kit ID; for KitRemoved it is the reference
// `sbx inspect` lists (a path, a kit name or a pinned registry reference); for KitsReordered it is "".
type Change struct {
	Kind ChangeKind
	Kit  string
}

func (c Change) String() string {
	if c.Kit == "" {
		return c.Kind.String()
	}
	return c.Kit + ": " + c.Kind.String()
}

// Status is the result of Check. Reason says why the state is Unknown.
type Status struct {
	State   State
	Changes []Change
	Reason  string
}

// Current is what `sbx kit inspect` reports for a kit now, or why it failed.
type Current struct {
	Image sbx.KitImage
	Err   error
}

// Input is everything Check compares.
type Input struct {
	Profile    *config.Profile    // nil: the profile was removed
	Refs       []string           // `sbx inspect`'s kits: the workload, then the mixins in order
	Applied    []sbx.AppliedKit   // from sbx.AppliedKits: the digests of the sandbox's kit images
	AppliedErr error              // from sbx.AppliedKits
	Current    map[string]Current // by catalog kit ID, for every kit of the profile
	Templates  []sbx.Template     // `sbx template ls`
}

// Check compares a sandbox with its profile in two parts. Which kits it has comes from Refs:
// the first is the workload, the rest are the mixins in order, each matched to a profile kit
// by its reference. Whether a kit's content changed comes from the digests: a kit is unchanged
// when what it builds to now is one of the sandbox's kit images (or, for a registry kit that
// sbx lists pinned, the pinned digest). The -kit-N images are not in Refs' order, so they are
// never paired by position. Anything it cannot follow makes the whole status Unknown.
func Check(in Input) Status {
	if in.Profile == nil {
		return Status{State: ProfileRemoved}
	}
	if in.AppliedErr != nil {
		return unknown(in.AppliedErr.Error())
	}
	if len(in.Applied) == 0 || len(in.Refs) == 0 {
		return unknown("the sandbox has no kits")
	}
	p := in.Profile
	for _, id := range append([]string{p.Workload}, p.Mixins...) {
		c, ok := in.Current[id]
		switch {
		case !ok:
			return unknown(fmt.Sprintf("%s was not inspected", id))
		case c.Err != nil:
			return unknown(fmt.Sprintf("%s: %v", id, c.Err))
		}
	}

	var changes []Change
	built := map[string]bool{}
	for _, a := range in.Applied {
		built[a.Digest] = true
	}
	w := in.Refs[0]
	if !in.same(w, p.Workload) {
		changes = append(changes, Change{WorkloadChanged, p.Workload})
	} else if ch, err := in.changed(w, p.Workload, built); err != nil {
		return unknown(err.Error())
	} else if ch {
		changes = append(changes, Change{KitChanged, p.Workload})
	}

	// Mixins: match each of the sandbox's mixins to a profile mixin by reference.
	applied := in.Refs[1:]
	matched := make([]string, len(applied)) // profile mixin ID per applied mixin, "" if none
	used := map[string]bool{}
	for i, a := range applied {
		for _, id := range p.Mixins {
			if !used[id] && in.same(a, id) {
				matched[i], used[id] = id, true
				break
			}
		}
	}
	var order []string
	for i, a := range applied {
		id := matched[i]
		if id == "" {
			changes = append(changes, Change{KitRemoved, a})
			continue
		}
		order = append(order, id)
		ch, err := in.changed(a, id, built)
		if err != nil {
			return unknown(err.Error())
		}
		if ch {
			changes = append(changes, Change{KitChanged, id})
		}
	}
	var kept []string
	for _, id := range p.Mixins {
		if !used[id] {
			changes = append(changes, Change{KitAdded, id})
		} else {
			kept = append(kept, id)
		}
	}
	if !slices.Equal(order, kept) {
		changes = append(changes, Change{Kind: KitsReordered})
	}

	if len(changes) == 0 {
		return Status{State: InSync}
	}
	return Status{State: OutOfDate, Changes: changes}
}

func unknown(reason string) Status { return Status{State: Unknown, Reason: reason} }

// same reports whether ref, a kit as `sbx inspect` lists it, is the catalog kit id. sbx lists a
// registry kit by its reference (the workload pinned by digest, a mixin as given on sbx
// v0.55.0), and a local kit by its path (sbx v0.55.0) or its kit name (v0.56.0); the name is
// read from the kit's current source tag.
func (in Input) same(ref, id string) bool {
	if ref == "" {
		return false
	}
	if ref == id {
		return true
	}
	cur := in.Current[id].Image
	if cur.Local() {
		if samePath(ref, id) {
			return true
		}
		name, ok := srcName(cur.Image)
		return ok && ref == name
	}
	return !filepath.IsAbs(ref) && registryRepo(ref) == registryRepo(id)
}

// changed reports whether kit id, listed as ref, builds to an image now that the sandbox was not
// built from. built holds the digests of the sandbox's kit images.
func (in Input) changed(ref, id string, built map[string]bool) (bool, error) {
	cur := in.Current[id].Image
	now, ok := sbx.CurrentDigest(cur, in.Templates)
	if cur.Local() {
		// No built image for the current source: sbx has not built it, so it changed.
		return !ok || !built[now], nil
	}
	if !ok {
		return false, fmt.Errorf("%s: sbx reports no digest", id)
	}
	if pin := sbx.Pinned(ref); pin != "" {
		return now != pin, nil
	}
	return !built[now], nil
}

var srcTag = regexp.MustCompile(`^(.+)-[0-9a-f]{12}$`)

// srcName is the kit name in a source image such as sbx-kit-src:example-kit-9eb78e1eae6a.
func srcName(image string) (string, bool) {
	_, tag, ok := strings.Cut(image[strings.LastIndex(image, "/")+1:], ":")
	if !ok {
		return "", false
	}
	m := srcTag.FindStringSubmatch(tag)
	if m == nil {
		return "", false
	}
	return m[1], true
}

func samePath(a, b string) bool {
	if !filepath.IsAbs(a) || !filepath.IsAbs(b) {
		return false
	}
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// registryRepo drops the digest, the tag and Docker Hub's implicit parts:
// docker.io/sbx/claude@sha256:... and sbx/claude:latest are both sbx/claude.
func registryRepo(ref string) string {
	ref, _, _ = strings.Cut(ref, "@")
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		ref = ref[:i]
	}
	for _, p := range []string{"docker.io/", "index.docker.io/", "registry-1.docker.io/"} {
		ref = strings.TrimPrefix(ref, p)
	}
	return strings.TrimPrefix(ref, "library/")
}
