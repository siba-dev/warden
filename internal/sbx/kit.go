package sbx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// KitSource is where a kit reference points.
type KitSource int

const (
	KitLocal KitSource = iota // a directory or ZIP file on this machine
	KitGit                    // git+https://... or git+ssh://...
	KitOCI                    // a registry reference such as ghcr.io/org/kit:1
)

func (s KitSource) String() string {
	return [...]string{"local", "git", "OCI"}[s]
}

// ociRef is the shape of a registry reference: [host[:port]/]path[:tag][@digest].
// It is a shape check only; whether the kit exists is not known until sbx pulls it.
var ociRef = regexp.MustCompile(`^(?:[a-zA-Z0-9-]+(?:\.[a-zA-Z0-9-]+)*(?::[0-9]+)?/)?` +
	`[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*(?:/[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*)*` +
	`(?::[A-Za-z0-9_][A-Za-z0-9_.-]{0,127})?(?:@sha256:[a-f0-9]{64})?$`)

// NormalizeKit classifies a kit reference the way `sbx --kit` reads it and returns the form
// warden stores: local paths absolute (with ~ expanded), remote references unchanged.
// Like sbx, a relative local path must be explicit (./x, ../x); a bare name is a registry reference.
func NormalizeKit(ref string) (string, KitSource, error) {
	ref = strings.TrimSpace(ref)
	switch {
	case ref == "":
		return "", 0, errors.New("the kit reference is required")
	case strings.HasPrefix(ref, "git+https://"), strings.HasPrefix(ref, "git+ssh://"):
		rest := ref[strings.Index(ref, "://")+3:]
		if host, _, _ := strings.Cut(rest, "/"); host == "" || strings.ContainsAny(ref, " \t") {
			return "", 0, fmt.Errorf("%q is not a valid git reference", ref)
		}
		return ref, KitGit, nil
	case strings.Contains(ref, "://"):
		return "", 0, fmt.Errorf("%q: git kits start with git+https:// or git+ssh://", ref)
	case isLocal(ref):
		p, err := expandHome(ref)
		if err != nil {
			return "", 0, err
		}
		if p, err = filepath.Abs(p); err != nil {
			return "", 0, err
		}
		return p, KitLocal, nil
	case ociRef.MatchString(ref):
		return ref, KitOCI, nil
	}
	return "", 0, fmt.Errorf("%q is not a path (start it with / ./ or ~/), a git+https:// URL or a registry reference", ref)
}

func isLocal(ref string) bool {
	for _, p := range []string{"/", "./", "../", "~", `.\`, `..\`, `\\`} {
		if strings.HasPrefix(ref, p) {
			return true
		}
	}
	return ref == "." || ref == ".." || filepath.IsAbs(ref) || filepath.VolumeName(ref) != ""
}

func expandHome(p string) (string, error) {
	if p != "~" && !strings.HasPrefix(p, "~/") && !strings.HasPrefix(p, `~\`) {
		return p, nil // ~user is not supported; filepath.Abs keeps it relative and the check fails
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, p[1:]), nil
}

// KitInfo is the part of `sbx kit inspect --format json` warden reads. The output is the kit's
// spec.yaml as JSON. Kind is normalised to "workload" or "mixin": a v2 spec calls a workload
// (agent) kit "sandbox" (spec.yaml may say "agent", which sbx v0.56.0 reports as "sandbox"),
// and v3 calls it "workload".
type KitInfo struct {
	SchemaVersion string `json:"schemaVersion" yaml:"schemaVersion"`
	Kind          string `json:"kind" yaml:"kind"`
	Name          string `json:"name" yaml:"name"`
	Version       string `json:"version" yaml:"version"`
	Description   string `json:"description" yaml:"description"`
	DisplayName   string `json:"displayName" yaml:"displayName"` // Name is used when it is empty
}

// InspectKit runs `sbx kit inspect` on a kit reference. It goes through the sbx daemon, which
// must be running; sbx fetches a git or OCI kit and may build a local one first (v3 source
// kits are built; sbx cannot load them offline).
func (Exec) InspectKit(ctx context.Context, ref string) (KitInfo, error) {
	out, err := run(ctx, cleanKitErr, "kit", "inspect", ref, "--format", "json")
	if err != nil {
		return KitInfo{}, err
	}
	return parseKit(out)
}

func parseKit(b []byte) (KitInfo, error) {
	var k KitInfo
	if err := json.Unmarshal(b, &k); err != nil {
		return k, fmt.Errorf("unexpected `sbx kit inspect` output: %w", err)
	}
	k.Kind = normKind(k.Kind)
	if k.Name == "" {
		k.Name = k.DisplayName
	}
	return k, nil
}

// normKind maps the kinds sbx reports to "workload" or "mixin"; anything else is kept as it is.
func normKind(k string) string {
	switch k {
	case "sandbox", "agent", "workload":
		return "workload"
	}
	return k
}

// cleanKitErr is cleanErr without sbx's "try: sbx kit inspect --help" hint (it does not help
// warden's users) and the "artifact:"/"manifest:" prefixes.
func cleanKitErr(stderr string, fallback error) string {
	var keep []string
	for _, l := range strings.Split(stderr, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), "try: sbx kit") {
			keep = append(keep, l)
		}
	}
	s := cleanErr(strings.Join(keep, "\n"), fallback)
	for _, p := range []string{"artifact: ", "manifest: "} {
		s = strings.TrimPrefix(s, p)
	}
	return s
}

// KitCheck is the result of CheckKit.
type KitCheck struct {
	ID       string    // the normalised reference, the form to store
	Source   KitSource //
	Info     KitInfo   // from sbx, for verified kits
	Verified bool      // sbx loaded it, and it is of the kind asked for
	Note     string    // why an acceptable kit is not verified
	Err      error     // the kit cannot be used
}

// FetchKit normalises ref and fetches its name, description and kind. A local kit directory is
// read from its spec.yaml (or spec.yml) directly: that needs no sbx daemon, no build and no
// permission for local kits, and it is instant. Anything else (a ZIP file, a directory without
// a spec file, a git or registry kit) goes through `sbx kit inspect`. Err is set when the kit
// cannot be read, Note when sbx is not installed. It does not compare the kind with anything,
// and it does not verify the kit; see CheckKit.
func FetchKit(ctx context.Context, c Client, ref string) KitCheck {
	if id, src, err := NormalizeKit(ref); err == nil && src == KitLocal {
		if info, ok, err := readSpec(id); ok || err != nil {
			return KitCheck{ID: id, Source: src, Info: info, Err: err}
		}
	}
	return inspectKit(ctx, c, ref)
}

// readSpec reads the spec file of kit directory dir. ok is false when dir is not a directory
// or has no spec file.
func readSpec(dir string) (KitInfo, bool, error) {
	for _, f := range []string{"spec.yaml", "spec.yml"} {
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			continue
		}
		var k KitInfo
		if err := yaml.Unmarshal(b, &k); err != nil {
			return k, true, fmt.Errorf("%s: %w", f, err)
		}
		k.Kind = normKind(k.Kind)
		return k, true, nil
	}
	return KitInfo{}, false, nil
}

// inspectKit normalises ref and loads it through `sbx kit inspect`.
func inspectKit(ctx context.Context, c Client, ref string) KitCheck {
	id, src, err := NormalizeKit(ref)
	r := KitCheck{ID: id, Source: src, Err: err}
	if err != nil {
		return r
	}
	if _, err := os.Stat(id); src == KitLocal && err != nil {
		r.Err = fmt.Errorf("%s does not exist", id)
		return r
	}
	r.Info, err = c.InspectKit(ctx, id)
	switch {
	case errors.Is(err, ErrNotInstalled):
		r.Note = err.Error()
	case err != nil:
		r.Err = err
	}
	return r
}

// CheckKit normalises ref and checks it through `sbx kit inspect`, which must load it and report
// kind want ("workload" or "mixin"). That needs the sbx daemon; for git and OCI references sbx
// fetches the kit, which needs the network and, for a private one, a login.
// A missing sbx leaves the kit unverified rather than rejected.
func CheckKit(ctx context.Context, c Client, ref, want string) KitCheck {
	r := inspectKit(ctx, c, ref)
	switch {
	case r.Err != nil, r.Note != "":
	case r.Info.Kind == "":
		r.Note = "sbx loaded it but did not report its type"
	case r.Info.Kind != want:
		r.Err = fmt.Errorf("this is a %s kit, not a %s", r.Info.Kind, want)
	default:
		r.Verified = true
	}
	return r
}

// Title is the name to show for the kit: its displayName (v3), else its name.
func (k KitInfo) Title() string {
	if k.DisplayName != "" {
		return k.DisplayName
	}
	return k.Name
}
