package kitsync

import (
	"path/filepath"
	"sort"
	"strings"
)

// maxName is the longest sandbox name warden makes.
const maxName = 63

// SandboxName is the name of the sandbox for a project with this profile:
// `<profile>-<project folder>`, lower case, with every run of characters other than a-z and 0-9
// turned into one hyphen, at most 63 characters. It is "" when either part has no letter or digit.
func SandboxName(profile, projectDir string) string {
	p, f := slug(profile), slug(filepath.Base(projectDir))
	if p == "" || f == "" {
		return ""
	}
	n := p + "-" + f
	if len(n) > maxName {
		n = strings.TrimRight(n[:maxName], "-")
	}
	return n
}

func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		} else {
			dash = true
		}
	}
	return b.String()
}

// Clashes takes each project's sandbox name (project directory -> name; "" for none) and
// returns, for every project that shares its name with another, the other projects, sorted.
// Warden cannot create a sandbox for those until the user renames a folder or picks another profile.
func Clashes(names map[string]string) map[string][]string {
	by := map[string][]string{}
	for dir, n := range names {
		if n != "" {
			by[n] = append(by[n], dir)
		}
	}
	out := map[string][]string{}
	for _, dirs := range by {
		if len(dirs) < 2 {
			continue
		}
		sort.Strings(dirs)
		for _, d := range dirs {
			for _, o := range dirs {
				if o != d {
					out[d] = append(out[d], o)
				}
			}
		}
	}
	return out
}
