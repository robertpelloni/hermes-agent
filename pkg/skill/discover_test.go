package skill

import (
	"os"
	"path/filepath"
	"testing"
)

func writeSkill(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestDiscoverReadsFrontmatter(t *testing.T) {
	root := t.TempDir()
	writeSkill(t, filepath.Join(root, "apple", "apple-notes", "SKILL.md"),
		"---\r\nname: apple-notes\r\ndescription: \"Manage Apple Notes via memo CLI.\"\r\nversion: 1.0.1\r\nmetadata:\r\n  hermes:\r\n    tags: [Notes]\r\n---\r\n\r\n# Apple Notes\r\n\r\nUse memo.\r\n")
	writeSkill(t, filepath.Join(root, "dev", "zebra", "SKILL.md"),
		"---\nname: zebra\ndescription: last one\n---\nbody\n")

	got, err := Discover(root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(got) != 2 || got[0].Name != "apple-notes" || got[1].Name != "zebra" {
		t.Fatalf("Discover names = %v, want [apple-notes zebra] sorted", []string{got[0].Name, got[1].Name})
	}
	if got[0].Description != "Manage Apple Notes via memo CLI." {
		t.Fatalf("description = %q, want quotes stripped", got[0].Description)
	}
	if got[0].Code == "" || got[0].Code[0] != '#' {
		t.Fatalf("Code should start at the markdown body, got %q", got[0].Code)
	}
}

func TestDiscoverFallbackAndMissingDir(t *testing.T) {
	root := t.TempDir()
	writeSkill(t, filepath.Join(root, "plain-skill", "SKILL.md"), "# No frontmatter\n")

	got, err := Discover(root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(got) != 1 || got[0].Name != "plain-skill" {
		t.Fatalf("fallback name = %+v, want parent dir name", got)
	}
	if _, err := Discover(filepath.Join(root, "nope")); err == nil {
		t.Fatal("Discover(missing dir) = nil error, want failure")
	}
}

func TestLoadDirRoundtrip(t *testing.T) {
	root := t.TempDir()
	writeSkill(t, filepath.Join(root, "a", "SKILL.md"),
		"---\nname: alpha\ndescription: first\n---\nbody\n")

	r := NewRepository()
	n, err := r.LoadDir(root)
	if err != nil {
		t.Fatalf("LoadDir: %v", err)
	}
	if n != 1 {
		t.Fatalf("LoadDir count = %d, want 1", n)
	}
	got, ok := r.Lookup("alpha")
	if !ok || got.Description != "first" {
		t.Fatalf("Lookup(alpha) = (%+v, %v), want registered skill", got, ok)
	}
}
