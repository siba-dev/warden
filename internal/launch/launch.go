// Package launch starts a project's sandbox: it works out which profile and sandbox name a
// directory gets, creates the sandbox if it does not exist yet and hands the terminal to its
// agent with `sbx run`. Both `warden run` and the TUI's enter key use it.
package launch

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/kitsync"
	"github.com/siba-dev/warden/internal/sbx"
)

// Plan is what to launch: a directory, the profile it runs with and the `sbx run` to do.
// Project is the saved project's path when the directory is one, otherwise "".
type Plan struct {
	Dir     string
	Project string
	Profile config.Profile
	Spec    sbx.RunSpec
}

// Resolve works out the plan for target, without calling sbx. target is a directory (an empty
// target is the current one) or the folder name of a saved project. profile picks the profile
// by name; it may be "" for a saved project with a profile, which is then used. A directory
// that is not a saved project needs a profile. The sandbox name is `<profile>-<folder>`, as
// for sandboxes created in the TUI, so both find the same sandbox.
func Resolve(s *config.Store, target, profile string) (Plan, error) {
	dir, project, err := find(s, target)
	if err != nil {
		return Plan{}, err
	}
	pn := strings.TrimSpace(profile)
	switch {
	case pn == "" && project == "":
		return Plan{}, fmt.Errorf("%s is not a warden project: choose a profile with --profile", config.Tilde(dir))
	case pn == "":
		if pn = s.ProfileOf(project); pn == "" {
			return Plan{}, fmt.Errorf("project %s has no profile: choose one with --profile, or in warden with s", config.Tilde(project))
		}
	}
	p, ok := s.Profile(pn)
	if !ok {
		if profile == "" {
			return Plan{}, fmt.Errorf("profile %s of project %s was removed: choose another with --profile, or in warden with s", pn, config.Tilde(project))
		}
		return Plan{}, fmt.Errorf("no profile named %q%s", pn, profileHint(s))
	}
	if miss := s.MissingKits(p); len(miss) > 0 {
		return Plan{}, fmt.Errorf("profile %s uses kits that are not in the catalog: %s", p.Name, strings.Join(miss, ", "))
	}
	name := kitsync.SandboxName(p.Name, dir)
	if name == "" {
		return Plan{}, fmt.Errorf("the profile or folder name has no letters or digits for a sandbox name")
	}
	if others := clashes(s, dir, project, name); len(others) > 0 {
		return Plan{}, fmt.Errorf("%s is also the sandbox name of %s: rename a folder or choose another profile", name, strings.Join(others, ", "))
	}
	if project != "" {
		dir = project
	}
	return Plan{Dir: dir, Project: project, Profile: p,
		Spec: sbx.RunSpec{Name: name, Workload: p.Workload, Project: dir, Mixins: append([]string(nil), p.Mixins...)}}, nil
}

// find turns target into an absolute directory and, when it is a saved project, that project.
func find(s *config.Store, target string) (dir, project string, err error) {
	if target == "" {
		target = "."
	}
	for _, d := range s.Dirs {
		if d == target { // a saved project, as the TUI passes it; sbx says so if it is gone
			return d, d, nil
		}
	}
	if fi, statErr := os.Stat(expand(target)); statErr == nil {
		if !fi.IsDir() {
			return "", "", fmt.Errorf("%s is not a directory", target)
		}
		if dir, err = filepath.Abs(expand(target)); err != nil {
			return "", "", err
		}
		for _, d := range s.Dirs {
			if sbx.SamePath(d, dir) {
				return dir, d, nil
			}
		}
		return dir, "", nil
	}
	var hits []string
	for _, d := range s.Dirs {
		if strings.EqualFold(filepath.Base(d), target) {
			hits = append(hits, d)
		}
	}
	switch len(hits) {
	case 0:
		return "", "", fmt.Errorf("%s is neither a directory nor a project's folder name", target)
	case 1:
		return hits[0], hits[0], nil
	}
	return "", "", fmt.Errorf("%s is the folder name of several projects (%s): give the path instead", target, tildes(hits))
}

// expand turns a leading ~ into the home directory (shells do this, but not for --x=~/y or on Windows).
func expand(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[1:])
		}
	}
	return p
}

// clashes lists the other projects whose sandbox would also be called name.
func clashes(s *config.Store, dir, project, name string) []string {
	var out []string
	for _, d := range s.Dirs {
		if d == project || sbx.SamePath(d, dir) {
			continue
		}
		if p := s.ProfileOf(d); p != "" && kitsync.SandboxName(p, d) == name {
			out = append(out, config.Tilde(d))
		}
	}
	return out
}

func profileHint(s *config.Store) string {
	if len(s.Profiles) == 0 {
		return ": there are no profiles yet, add one in warden with p"
	}
	names := make([]string, len(s.Profiles))
	for i, p := range s.Profiles {
		names[i] = p.Name
	}
	return " (profiles: " + strings.Join(names, ", ") + ")"
}

func tildes(dirs []string) string {
	out := make([]string, len(dirs))
	for i, d := range dirs {
		out[i] = config.Tilde(d)
	}
	return strings.Join(out, ", ")
}

// Options say how Start talks to the user.
type Options struct {
	// Say reports warden's own progress.
	Say func(string)
	// Update is asked whether to update an existing sandbox that is out of date with its
	// profile (st lists what changed) before attaching. Updating recreates it: everything
	// outside the workspace is lost. nil: do not check, attach as it is.
	Update func(name string, st kitsync.Status, running bool) bool
	// Recreate updates an existing sandbox without checking or asking (the caller asked already).
	Recreate bool
	// Log, when set, gets sbx's output while it checks (and may build) the kits and removes
	// the old sandbox before creating one (see sbx.WithLog). `sbx run` writes to the terminal itself.
	Log io.Writer
}

// Prepare asks sbx whether the plan's sandbox exists. It refuses when a sandbox of that name
// belongs to another directory. When it exists, it checks whether it still matches its profile
// and asks o.Update whether to update it. Before creating or recreating a sandbox it checks
// every kit with `sbx kit inspect`, so a broken kit stops it before anything is removed or made;
// an update then removes the old sandbox, and Spec.Exists is false so `sbx run` creates it again.
func Prepare(ctx context.Context, c sbx.Client, p *Plan, o Options) error {
	say := o.Say
	if say == nil {
		say = func(string) {}
	}
	quiet := sbx.WithLog(ctx, nil) // the status check's kit inspects are not shown
	if o.Log != nil {
		ctx = sbx.WithLog(ctx, o.Log)
	}
	list, err := c.List(ctx)
	if err != nil {
		return err
	}
	var cur *sbx.Sandbox
	for i, x := range list {
		if x.Name != p.Spec.Name {
			continue
		}
		if len(x.Workspaces) == 0 || !sbx.SamePath(x.Workspaces[0], p.Dir) {
			where := "no local workspace"
			if len(x.Workspaces) > 0 {
				where = config.Tilde(x.Workspaces[0])
			}
			return fmt.Errorf("a sandbox named %s already exists for %s: remove it with sbx rm %s, or rename the folder", x.Name, where, x.Name)
		}
		cur = &list[i]
	}
	recreate := false
	if cur != nil {
		recreate = o.Recreate
		if !recreate && o.Update != nil {
			say("Checking whether " + cur.Name + " matches profile " + p.Profile.Name + "…")
			switch st := kitsync.Gather(quiet, c, cur.Name, p.Profile); st.State {
			case kitsync.OutOfDate:
				recreate = o.Update(cur.Name, st, cur.Status == "running")
			case kitsync.Unknown:
				say("Its status is unknown (" + st.Reason + "); attaching to it as it is.")
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
		}
		if !recreate {
			p.Spec.Exists = true
			return nil
		}
	}
	say("Checking the kits of profile " + p.Profile.Name + "…")
	for _, id := range append([]string{p.Spec.Workload}, p.Spec.Mixins...) {
		if _, err := c.KitImage(ctx, id); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("kit %s: %w", config.Tilde(id), err)
		}
	}
	if recreate {
		say("Removing " + cur.Name + " to create it again from profile " + p.Profile.Name + "…")
		if err := c.Remove(ctx, cur.Name); err != nil {
			return fmt.Errorf("removing %s: %w", cur.Name, err)
		}
	}
	p.Spec.Exists = false
	return nil
}

// Start prepares the plan and runs `sbx run` on the given terminal streams until the agent exits.
func Start(ctx context.Context, c sbx.Client, p Plan, o Options, in io.Reader, out, errw io.Writer) error {
	if err := Prepare(ctx, c, &p, o); err != nil {
		return err
	}
	say := o.Say
	if say == nil {
		say = func(string) {}
	}
	if p.Spec.Exists {
		say("Attaching to " + p.Spec.Name + "…")
	} else {
		say("Creating " + p.Spec.Name + " from profile " + p.Profile.Name + ", then attaching…")
	}
	return c.Run(ctx, p.Spec, in, out, errw)
}

// ReadLine reads one line (an answer to a question) a byte at a time, so nothing after it is
// taken from what the agent reads next. A trailing \r is dropped.
func ReadLine(r io.Reader) string {
	var b []byte
	one := make([]byte, 1)
	for {
		n, err := r.Read(one)
		if n == 1 {
			if one[0] == '\n' {
				break
			}
			b = append(b, one[0])
		}
		if err != nil {
			break
		}
	}
	return strings.TrimSuffix(string(b), "\r")
}
