package skin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadRejectsTraversalSkinNames(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERMES_HOME", home)

	// A YAML file outside the skins directory that a traversal name
	// would reach: "../outside" resolves to <home>/outside.yaml.
	outside := "name: outside\ntool_prefix: \"X\"\n"
	if err := os.WriteFile(filepath.Join(home, "outside.yaml"), []byte(outside), 0644); err != nil {
		t.Fatalf("write outside skin: %v", err)
	}

	for _, name := range []string{"", " ", ".", "..", "../outside", "..\\outside", "a/b", "a\\b", "/abs", "C:evil"} {
		s, err := Load(name)
		if err == nil {
			t.Errorf("Load(%q) = %+v, want invalid skin name error", name, s)
			continue
		}
		if !strings.Contains(err.Error(), "invalid skin name") {
			t.Errorf("Load(%q) error = %q, want invalid skin name", name, err)
		}
	}
}

func TestLoadUserSkinInsideSkinsDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERMES_HOME", home)

	skinsDir := filepath.Join(home, "skins")
	if err := os.MkdirAll(skinsDir, 0755); err != nil {
		t.Fatalf("mkdir skins: %v", err)
	}
	if err := os.WriteFile(filepath.Join(skinsDir, "custom.yaml"), []byte("name: custom\ntool_prefix: \"#\"\n"), 0644); err != nil {
		t.Fatalf("write user skin: %v", err)
	}

	s, err := Load("custom")
	if err != nil {
		t.Fatalf("Load(custom) error: %v", err)
	}
	if s.Name != "custom" || s.ToolPrefix != "#" {
		t.Fatalf("Load(custom) = %+v, want name custom and prefix #", s)
	}
}

func TestLoadBuiltinSkinStillWorks(t *testing.T) {
	t.Setenv("HERMES_HOME", t.TempDir())

	s, err := Load("default")
	if err != nil {
		t.Fatalf("Load(default) error: %v", err)
	}
	if s.Name != "default" {
		t.Fatalf("Load(default) name = %q, want default", s.Name)
	}
	if _, err := Load("no-such-skin"); err == nil {
		t.Fatal("Load(no-such-skin) = nil error, want not found")
	}
}
