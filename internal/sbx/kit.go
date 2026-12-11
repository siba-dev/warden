package sbx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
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
	SchemaVersion string `json:"schemaVersion"`
	Kind          string `json:"kind"`
	Name          string `json:"name"`
	Version       string `json:"version"`
	Description   string `json:"description"`
}

// InspectKit runs `sbx kit inspect --offline` on a local directory or ZIP. Offline, it needs neither
// the sbx daemon nor a login, but it accepts only local references.
func (Exec) InspectKit(ctx context.Context, ref string) (KitInfo, error) {
	path, err := exec.LookPath("sbx")
	if err != nil {
		return KitInfo{}, ErrNotInstalled
	}
	cmd := exec.CommandContext(ctx, path, "--no-input", "kit", "inspect", ref, "--format", "json", "--offline")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return KitInfo{}, fmt.Errorf("sbx kit inspect: %w", ctx.Err())
		}
		return KitInfo{}, errors.New(cleanKitErr(errb.String(), err))
	}
	return parseKit(out.Bytes())
}

func parseKit(b []byte) (KitInfo, error) {
	var k KitInfo
	if err := json.Unmarshal(b, &k); err != nil {
		return k, fmt.Errorf("unexpected `sbx kit inspect` output: %w", err)
	}
	k.Kind = normKind(k.Kind)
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
	Info     KitInfo   // from sbx, for verified local kits
	Verified bool      // sbx loaded it, and it is of the kind asked for; remote kits are never verified
	Note     string    // why an acceptable kit is not verified
	Err      error     // the kit cannot be used
}

// CheckKit normalises ref and checks what can be checked without the network or a login:
// local kits through `sbx kit inspect --offline`, which must report kind want ("workload" or
// "mixin"); git and OCI references by shape only, so their kind is taken as given.
// A missing sbx leaves a local kit unverified rather than rejected.
func CheckKit(ctx context.Context, c Client, ref, want string) KitCheck {
	id, src, err := NormalizeKit(ref)
	r := KitCheck{ID: id, Source: src, Err: err}
	if err != nil {
		return r
	}
	if src != KitLocal {
		r.Note = "sbx checks it when a sandbox uses it"
		return r
	}
	if _, err := os.Stat(id); err != nil {
		r.Err = fmt.Errorf("%s does not exist", id)
		return r
	}
	r.Info, err = c.InspectKit(ctx, id)
	switch {
	case errors.Is(err, ErrNotInstalled):
		r.Note = err.Error()
	case err != nil:
		r.Err = err
	case r.Info.Kind != want:
		r.Err = fmt.Errorf("this is a %s kit, not a %s", r.Info.Kind, want)
	default:
		r.Verified = true
	}
	return r
}
