package skill

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Discover walks dir recursively for SKILL.md files and returns the
// skills they define, sorted by name. The on-disk skill format is a
// SKILL.md with a YAML frontmatter block (`name:`, `description:`),
// the same format the Python agent loads from skills/.
//
// A skill whose frontmatter carries no name falls back to its parent
// directory's name, so a minimally-authored skill still registers.
// Files that cannot be read abort the walk: a silently partial skill
// set is worse than a loud failure at startup.
func Discover(dir string) ([]*Skill, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("skill dir: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("skill dir %s is not a directory", dir)
	}

	var skills []*Skill
	err = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() != "SKILL.md" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		skills = append(skills, parseSkillMD(string(data), filepath.Base(filepath.Dir(path))))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(skills, func(i, j int) bool { return skills[i].Name < skills[j].Name })
	return skills, nil
}

// LoadDir discovers skills under dir and registers each into the
// repository, returning how many were registered. Registering in
// name order keeps duplicate-name overwrites deterministic: the
// lexicographically last registration wins.
func (r *Repository) LoadDir(dir string) (int, error) {
	skills, err := Discover(dir)
	if err != nil {
		return 0, err
	}
	for _, s := range skills {
		if err := r.Register(s); err != nil {
			return 0, fmt.Errorf("register %s: %w", s.Name, err)
		}
	}
	return len(skills), nil
}

// parseSkillMD extracts name/description from a leading frontmatter
// block (delimited by `---` lines) and keeps the remaining markdown
// as the skill's code/body. Only the two top-level keys the loader
// needs are read; the frontmatter grammar is flat `key: value` lines,
// so a hand parser avoids pulling a YAML dependency into the binary.
func parseSkillMD(content, fallbackName string) *Skill {
	s := &Skill{Name: fallbackName}
	lines := strings.Split(content, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		s.Code = content
		return s
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		if strings.TrimSpace(line) == "---" {
			end = i
			break
		}
		// Top-level keys only: nested metadata is indented.
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		// Frontmatter descriptions are commonly double-quoted.
		value = strings.Trim(value, `"`)
		switch strings.TrimSpace(key) {
		case "name":
			if value != "" {
				s.Name = value
			}
		case "description":
			s.Description = value
		}
	}
	if end >= 0 {
		s.Code = strings.TrimLeft(strings.Join(lines[end+1:], "\n"), "\r\n")
	} else {
		s.Code = content
	}
	return s
}
