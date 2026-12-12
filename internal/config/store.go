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
	Kits     []Kit     // the kit catalog, in the order the user added them
	Profiles []Profile // saved agent + kits combinations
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
	currentVersion = 1
)

// file is the on-disk format of config.json. All of warden's settings live here.
type file struct {
	Version  int       `json:"version"`
	Projects []string  `json:"projects"`
	Kits     []Kit     `json:"kits"`
	Profiles []Profile `json:"profiles"`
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
		var f file
		if err := json.Unmarshal(b, &f); err != nil {
			return nil, fmt.Errorf("%s: %w", s.path, err)
		}
		if f.Version > currentVersion {
			return nil, fmt.Errorf("%s is version %d but this warden only reads up to %d: update warden", s.path, f.Version, currentVersion)
		}
		s.Dirs, s.Kits, s.Profiles = f.Projects, f.Kits, f.Profiles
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

func (s *Store) Remove(dir string) error {
	s.Dirs = slices.DeleteFunc(s.Dirs, func(d string) bool { return d == dir })
	return s.save()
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
	f := file{currentVersion, append([]string{}, s.Dirs...), append([]Kit{}, s.Kits...), make([]Profile, len(s.Profiles))}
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
