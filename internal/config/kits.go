package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/siba-dev/warden/internal/sbx"
)

// Kit is one entry of the kit catalog. ID is what warden hands to `sbx --kit`: an absolute
// local path, a git URL or an OCI reference. It is the kit's key and never changes.
type Kit struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Profile is a saved agent plus kits. Name is its key (compared case-insensitively) and never
// changes. Kits holds kit IDs from the catalog, in catalog order.
type Profile struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Agent       string   `json:"agent"`
	Kits        []string `json:"kits"`
}

// Kit returns the catalog entry with this id.
func (s *Store) Kit(id string) (Kit, bool) {
	i := slices.IndexFunc(s.Kits, func(k Kit) bool { return k.ID == id })
	if i < 0 {
		return Kit{}, false
	}
	return s.Kits[i], true
}

// AddKit adds k to the catalog and saves. The id must be new; normalise it first (sbx.NormalizeKit).
func (s *Store) AddKit(k Kit) error {
	k = trimKit(k)
	if err := checkKit(k); err != nil {
		return err
	}
	if _, ok := s.Kit(k.ID); ok {
		return fmt.Errorf("a kit with id %s already exists", k.ID)
	}
	old := s.Kits
	s.Kits = append(slices.Clone(s.Kits), k)
	return s.commit(func() { s.Kits = old })
}

// UpdateKit changes the name and description of the kit with k.ID and saves. The id itself cannot change.
func (s *Store) UpdateKit(k Kit) error {
	k = trimKit(k)
	if err := checkKit(k); err != nil {
		return err
	}
	i := slices.IndexFunc(s.Kits, func(x Kit) bool { return x.ID == k.ID })
	if i < 0 {
		return fmt.Errorf("no kit with id %s", k.ID)
	}
	old := s.Kits
	s.Kits = slices.Clone(s.Kits)
	s.Kits[i] = k
	return s.commit(func() { s.Kits = old })
}

// RemoveKit deletes a kit from the catalog and saves. It refuses while a profile uses the kit.
func (s *Store) RemoveKit(id string) error {
	var users []string
	for _, p := range s.Profiles {
		if slices.Contains(p.Kits, id) {
			users = append(users, p.Name)
		}
	}
	if len(users) > 0 {
		return fmt.Errorf("kit is used by %s %s: remove it there first", plural(len(users), "profile", "profiles"), strings.Join(users, ", "))
	}
	old := s.Kits
	s.Kits = slices.DeleteFunc(slices.Clone(s.Kits), func(k Kit) bool { return k.ID == id })
	return s.commit(func() { s.Kits = old })
}

// Profile returns the profile with this name, compared case-insensitively.
func (s *Store) Profile(name string) (Profile, bool) {
	i := s.profileIndex(name)
	if i < 0 {
		return Profile{}, false
	}
	return s.Profiles[i], true
}

func (s *Store) profileIndex(name string) int {
	name = strings.TrimSpace(name)
	return slices.IndexFunc(s.Profiles, func(p Profile) bool { return strings.EqualFold(p.Name, name) })
}

// AddProfile validates p, puts its kits in catalog order and saves. The name must be new.
func (s *Store) AddProfile(p Profile) error {
	p, err := s.checkProfile(p)
	if err != nil {
		return err
	}
	if s.profileIndex(p.Name) >= 0 {
		return fmt.Errorf("a profile named %q already exists", p.Name)
	}
	old := s.Profiles
	s.Profiles = append(slices.Clone(s.Profiles), p)
	return s.commit(func() { s.Profiles = old })
}

// UpdateProfile replaces the profile with p.Name (case-insensitive) and saves. The name keeps its stored spelling.
func (s *Store) UpdateProfile(p Profile) error {
	p, err := s.checkProfile(p)
	if err != nil {
		return err
	}
	i := s.profileIndex(p.Name)
	if i < 0 {
		return fmt.Errorf("no profile named %q", p.Name)
	}
	p.Name = s.Profiles[i].Name
	old := s.Profiles
	s.Profiles = slices.Clone(s.Profiles)
	s.Profiles[i] = p
	return s.commit(func() { s.Profiles = old })
}

// RemoveProfile deletes the profile with this name and saves.
func (s *Store) RemoveProfile(name string) error {
	i := s.profileIndex(name)
	if i < 0 {
		return nil
	}
	old := s.Profiles
	s.Profiles = slices.Delete(slices.Clone(s.Profiles), i, i+1)
	return s.commit(func() { s.Profiles = old })
}

// MissingKits lists the kits p uses that are not in the catalog (only possible in a hand-edited file).
func (s *Store) MissingKits(p Profile) []string {
	var out []string
	for _, id := range p.Kits {
		if _, ok := s.Kit(id); !ok {
			out = append(out, id)
		}
	}
	return out
}

// commit saves, and on failure undoes the in-memory change so memory matches the file.
func (s *Store) commit(undo func()) error {
	if err := s.save(); err != nil {
		undo()
		return err
	}
	return nil
}

func trimKit(k Kit) Kit {
	return Kit{strings.TrimSpace(k.ID), strings.TrimSpace(k.Name), strings.TrimSpace(k.Description)}
}

func checkKit(k Kit) error {
	switch {
	case k.ID == "":
		return errors.New("the kit reference is required")
	case k.Name == "":
		return errors.New("the name is required")
	}
	return nil
}

// checkProfile trims p, checks it against the agents and the catalog, and returns it with its
// kits in catalog order.
func (s *Store) checkProfile(p Profile) (Profile, error) {
	p.Name, p.Description, p.Agent = strings.TrimSpace(p.Name), strings.TrimSpace(p.Description), strings.TrimSpace(p.Agent)
	switch {
	case p.Name == "":
		return p, errors.New("the name is required")
	case !slices.Contains(sbx.Agents, p.Agent):
		return p, fmt.Errorf("unknown agent %q", p.Agent)
	}
	for i, id := range p.Kits {
		if _, ok := s.Kit(id); !ok {
			return p, fmt.Errorf("kit %s is not in the catalog", id)
		}
		if slices.Contains(p.Kits[:i], id) {
			return p, fmt.Errorf("kit %s is listed twice", id)
		}
	}
	var kits []string
	for _, k := range s.Kits {
		if slices.Contains(p.Kits, k.ID) {
			kits = append(kits, k.ID)
		}
	}
	p.Kits = kits
	return p, nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
