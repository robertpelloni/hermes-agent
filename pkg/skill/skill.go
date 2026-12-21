package skill

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Skill represents a learned capability.
type Skill struct {
	Name        string
	Description string
	Code        string
	UsageCount  int
}

// Repository manages agent skills.
type Repository struct {
	mu    sync.RWMutex
	skills map[string]*Skill
}

// NewRepository creates a new skill repository.
func NewRepository() *Repository {
	return &Repository{skills: make(map[string]*Skill)}
}

// Register adds a new skill. The skill is copied on the way in, so
// later mutation of the caller's value cannot rewrite the stored
// skill. A nil skill or an empty name is rejected instead of
// panicking on the name dereference. The name is stored trimmed, so
// a padded registration stays addressable by its plain name (the
// same normalization pkg/scheduler and pkg/compat apply).
func (r *Repository) Register(s *Skill) error {
	if s == nil {
		return fmt.Errorf("cannot register nil skill")
	}
	name := strings.TrimSpace(s.Name)
	if name == "" {
		return fmt.Errorf("skill must have a name")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	stored := *s
	stored.Name = name
	r.skills[stored.Name] = &stored
	fmt.Printf("[hermes:skill] Registered: %s\n", stored.Name)
	return nil
}

// Lookup finds a skill by name. It returns a copy, so the caller
// cannot mutate the stored skill (for example its usage count)
// without the repository lock.
func (r *Repository) Lookup(name string) (*Skill, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.skills[strings.TrimSpace(name)]
	if !ok {
		return nil, false
	}
	out := *s
	return &out, true
}

// List returns all skills as copies, sorted by name so the order
// does not depend on map iteration.
func (r *Repository) List() []*Skill {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*Skill, 0, len(r.skills))
	for _, s := range r.skills {
		cp := *s
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
