// Package config persists warden's settings (config.json): projects, kits and profiles.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Store struct {
	path     string
	Dirs     []string
	Assigned map[string]string // project directory -> the name of its profile; may name a removed profile
	Kits     []Kit             // the kit catalog, in the order the user added them
	Profiles []Profile         // saved agent + kits combinations
}

// Tilde shortens a path under the home directory to ~/...
func Tilde(p string) string {
	if h, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, h) {
		return "~" + strings.TrimPrefix(p, h)
	}
	return p
}

// ConfigDir is warden's folder inside the user config dir.
func ConfigDir() (string, error) {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfg, "warden"), nil
}

// Reset deletes warden's whole config folder. A folder that is already gone is not an error.
func Reset() error {
	dir, err := ConfigDir()
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

const (
	fileName   = "config.json"
	legacyName = "projects.json" // before settings moved into one file: a bare JSON list of paths
	// currentVersion is the config format this build writes. Bump it when the format changes,
	// and add a migration in Open for the old one.
	currentVersion = 2
)

// file is the on-disk format of config.json. All of warden's settings live here.
// Version 1 stored projects as a list of paths; version 2 stores objects with a profile.
type file struct {
	Version  int       `json:"version"`
	Projects []project `json:"projects"`
	Kits     []Kit     `json:"kits"`
	Profiles []Profile `json:"profiles"`
}

type project struct {
	Path    string `json:"path"`
	Profile string `json:"profile,omitempty"`
}

// decode reads config.json in any version up to currentVersion. A version 1 file is migrated
// in memory; the next save writes version 2.
func decode(b []byte) (file, error) {
	var raw struct {
		Version  int             `json:"version"`
		Projects json.RawMessage `json:"projects"`
		Kits     []Kit           `json:"kits"`
		Profiles []Profile       `json:"profiles"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return file{}, err
	}
	if raw.Version > currentVersion {
		return file{}, fmt.Errorf("version %d but this warden only reads up to %d: update warden", raw.Version, currentVersion)
	}
	f := file{Version: raw.Version, Kits: raw.Kits, Profiles: raw.Profiles}
	if len(raw.Projects) == 0 || string(raw.Projects) == "null" {
		return f, nil
	}
	if raw.Version <= 1 {
		var paths []string
		if err := json.Unmarshal(raw.Projects, &paths); err != nil {
			return file{}, err
		}
		for _, p := range paths {
			f.Projects = append(f.Projects, project{Path: p})
		}
		return f, nil
	}
	return f, json.Unmarshal(raw.Projects, &f.Projects)
}

func (s *Store) load(f file) {
	s.Kits, s.Profiles, s.Assigned = f.Kits, f.Profiles, map[string]string{}
	for _, p := range f.Projects {
		s.Dirs = append(s.Dirs, p.Path)
		if p.Profile != "" {
			s.Assigned[p.Path] = p.Profile
		}
	}
}

// Open loads the settings from the user config dir. A missing file means a fresh start,
// and a legacy projects.json is migrated to config.json once.
func Open() (*Store, error) {
	dir, err := ConfigDir()
	if err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, fileName)}
	b, err := os.ReadFile(s.path)
	switch {
	case err == nil:
		f, err := decode(b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.path, err)
		}
		s.load(f)
		return s, nil
	case errors.Is(err, os.ErrNotExist):
		return s, s.migrateLegacy(filepath.Join(dir, legacyName))
	default:
		return nil, err
	}
}

// migrateLegacy moves a pre-config.json projects list into the new file, then removes the old one.
func (s *Store) migrateLegacy(legacy string) error {
	b, err := os.ReadFile(legacy)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &s.Dirs); err != nil {
		return fmt.Errorf("%s: %w", legacy, err)
	}
	if err := s.save(); err != nil {
		return err
	}
	_ = os.Remove(legacy) // config.json is written, so a leftover only costs a stale file
	return nil
}

// Add stores dir (once) and saves.
func (s *Store) Add(dir string) error {
	if !slices.Contains(s.Dirs, dir) {
		s.Dirs = append(s.Dirs, dir)
	}
	return s.save()
}

// Remove forgets dir and its profile, and saves.
func (s *Store) Remove(dir string) error {
	s.Dirs = slices.DeleteFunc(s.Dirs, func(d string) bool { return d == dir })
	delete(s.Assigned, dir)
	return s.save()
}

// ProfileOf is the name of the profile assigned to project dir, or "". The profile may have
// been removed since; look it up with Profile.
func (s *Store) ProfileOf(dir string) string { return s.Assigned[dir] }

// Assign gives project dir the profile with this name and saves; "" clears it. The profile
// must exist, and is stored with its own spelling.
func (s *Store) Assign(dir, name string) error {
	if !slices.Contains(s.Dirs, dir) {
		return fmt.Errorf("%s is not a project", dir)
	}
	old, had := s.Assigned[dir]
	undo := func() {
		if had {
			s.Assigned[dir] = old
		} else {
			delete(s.Assigned, dir)
		}
	}
	if s.Assigned == nil {
		s.Assigned = map[string]string{}
	}
	if strings.TrimSpace(name) == "" {
		delete(s.Assigned, dir)
		return s.commit(undo)
	}
	p, ok := s.Profile(name)
	if !ok {
		return fmt.Errorf("no profile named %q", name)
	}
	s.Assigned[dir] = p.Name
	return s.commit(undo)
}

// save writes config.json through a temp file so a crash never leaves it half-written.
// A store without a path (tests) stays in memory.
func (s *Store) save() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	f := file{currentVersion, []project{}, append([]Kit{}, s.Kits...), make([]Profile, len(s.Profiles))}
	for _, d := range s.Dirs {
		f.Projects = append(f.Projects, project{Path: d, Profile: s.Assigned[d]})
	}
	for i, p := range s.Profiles {
		p.Mixins = append([]string{}, p.Mixins...)
		f.Profiles[i] = p
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
