package sbx

import (
	"cmp"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// norm makes paths comparable: symlinks resolved (on Fedora Atomic /home is /var/home),
// cleaned, and lower-cased where the filesystem is case-insensitive by default.
func norm(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		p = strings.ToLower(p)
	}
	return p
}

// Group returns, for each project directory, the sandboxes whose first workspace is that
// directory, running ones first, then by name. A sandbox belongs only to its first (primary)
// workspace: later workspaces are extra mounts and do not count, and neither do parent
// directories. Detached sandboxes have no workspaces and never match.
func Group(list []Sandbox, dirs []string) map[string][]Sandbox {
	out := make(map[string][]Sandbox, len(dirs))
	for _, d := range dirs {
		p := norm(d)
		for _, s := range list {
			if len(s.Workspaces) > 0 && norm(s.Workspaces[0]) == p {
				out[d] = append(out[d], s)
			}
		}
		slices.SortStableFunc(out[d], func(a, b Sandbox) int {
			return cmp.Or(cmp.Compare(b2i(b.Status == "running"), b2i(a.Status == "running")), cmp.Compare(a.Name, b.Name))
		})
	}
	return out
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
