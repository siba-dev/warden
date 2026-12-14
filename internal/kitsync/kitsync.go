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
	Applied    []sbx.AppliedKit   // from sbx.AppliedKits, in -kit-N order
	AppliedErr error              // from sbx.AppliedKits
	Current    map[string]Current // by catalog kit ID, for every kit of the profile
	Templates  []sbx.Template     // `sbx template ls`
}

// Check compares a sandbox with its profile. Kits are matched by position: -kit-0 is the
// workload, the rest are the mixins in order, as `sbx create WORKLOAD PROJECT --kit ...` builds
// them. Each position is checked against the reference `sbx inspect` lists for it before
// digests are compared. Anything it cannot follow makes the whole status Unknown.
func Check(in Input) Status {
	if in.Profile == nil {
		return Status{State: ProfileRemoved}
	}
	if in.AppliedErr != nil {
		return unknown(in.AppliedErr.Error())
	}
	if len(in.Applied) == 0 {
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
	// Workload: position 0.
	w := in.Applied[0]
	if !in.same(w, p.Workload) {
		changes = append(changes, Change{WorkloadChanged, p.Workload})
	} else if ch, err := in.changed(w, p.Workload); err != nil {
		return unknown(err.Error())
	} else if ch {
		changes = append(changes, Change{KitChanged, p.Workload})
	}

	// Mixins: positions 1..n. Match each applied mixin to a profile mixin by reference.
	applied := in.Applied[1:]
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
			changes = append(changes, Change{KitRemoved, a.Ref})
			continue
		}
		order = append(order, id)
		ch, err := in.changed(a, id)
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

// same reports whether the applied kit a is the catalog kit id. `sbx inspect` lists a registry
// kit by its reference pinned by digest, and a local kit by its path (sbx v0.55.0) or its kit
// name (v0.56.0); the name is read from the kit's current source tag.
func (in Input) same(a sbx.AppliedKit, id string) bool {
	if a.Ref == "" {
		return false
	}
	if a.Ref == id {
		return true
	}
	cur := in.Current[id].Image
	if cur.Local() {
		if samePath(a.Ref, id) {
			return true
		}
		name, ok := srcName(cur.Image)
		return ok && a.Ref == name
	}
	return a.Pinned() != "" && registryRepo(a.Ref) == registryRepo(id)
}

// changed reports whether kit id builds to another image now than a was built from.
func (in Input) changed(a sbx.AppliedKit, id string) (bool, error) {
	cur := in.Current[id].Image
	now, ok := sbx.CurrentDigest(cur, in.Templates)
	if cur.Local() {
		// No built image for the current source: sbx has not built it, so it changed.
		return !ok || now != a.Digest, nil
	}
	if !ok {
		return false, fmt.Errorf("%s: sbx reports no digest", id)
	}
	was := a.Pinned()
	if was == "" {
		was = a.Digest
	}
	return now != was, nil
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
