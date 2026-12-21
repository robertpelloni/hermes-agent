package tools

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSearchContentRejectsInvalidRegex(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello\n"), 0644); err != nil {
		t.Fatal(err)
	}
	// Must return an error, not panic via regexp.MustCompile.
	if _, err := searchContentHandler(map[string]any{"pattern": "[", "path": dir}, nil); err == nil {
		t.Fatal("expected error for invalid regex, got nil")
	}
}

func TestSearchContentFindsMatch(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello world\nsecond line\n"), 0644); err != nil {
		t.Fatal(err)
	}
	out, err := searchContentHandler(map[string]any{"pattern": "world", "path": dir}, nil)
	if err != nil {
		t.Fatalf("searchContentHandler error: %v", err)
	}
	m, ok := out.(map[string]any)
	if !ok {
		t.Fatalf("result type = %T, want map[string]any", out)
	}
	if m["count"] != 1 {
		t.Fatalf("count = %v, want 1 (%v)", m["count"], m)
	}
}

func TestListDirectoryRejectsNegativeLimitWithoutPanic(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello\n"), 0644); err != nil {
		t.Fatal(err)
	}
	// A negative limit previously made make([]entry, 0, min(len, limit)) panic.
	out, err := listDirectoryHandler(map[string]any{"path": dir, "limit": float64(-5)}, nil)
	if err != nil {
		t.Fatalf("listDirectoryHandler error: %v", err)
	}
	if out.(map[string]any)["count"] != 1 {
		t.Fatalf("count = %v, want 1", out.(map[string]any)["count"])
	}
}

func TestFindFilesNegativeLimitUsesDefault(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package x\n"), 0644); err != nil {
		t.Fatal(err)
	}
	out, err := findFilesHandler(map[string]any{"pattern": "*.go", "path": dir, "limit": "-3"}, nil)
	if err != nil {
		t.Fatalf("findFilesHandler error: %v", err)
	}
	if out.(map[string]any)["count"] != 1 {
		t.Fatalf("count = %v, want 1", out.(map[string]any)["count"])
	}
}

func TestSearchContentContextAroundMatch(t *testing.T) {
	dir := t.TempDir()
	content := "alpha\nbeta needle\ngamma\ndelta\n"
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	out, err := searchContentHandler(map[string]any{"pattern": "needle", "path": dir, "context": float64(1)}, nil)
	if err != nil {
		t.Fatalf("searchContentHandler error: %v", err)
	}
	m := out.(map[string]any)
	if m["count"] != 1 {
		t.Fatalf("count = %v, want 1 (%v)", m["count"], m)
	}
}

func TestSearchContentStreamsLargeFile(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	for i := 0; i < 5000; i++ {
		b.WriteString("filler line\n")
	}
	b.WriteString("last needle\n")
	if err := os.WriteFile(filepath.Join(dir, "big.txt"), []byte(b.String()), 0644); err != nil {
		t.Fatal(err)
	}
	out, err := searchContentHandler(map[string]any{"pattern": "needle", "path": dir}, nil)
	if err != nil {
		t.Fatalf("searchContentHandler error: %v", err)
	}
	if out.(map[string]any)["count"] != 1 {
		t.Fatalf("count = %v, want 1", out.(map[string]any)["count"])
	}
}

func TestMatchesGlobFilterRecursivePatterns(t *testing.T) {
	cases := []struct {
		pattern, rel string
		want         bool
	}{
		{"*.go", "a.go", true},
		{"*.go", "sub/a.go", true},
		{"*.go", "sub/a.txt", false},
		{"**/*.ts", "a.ts", true},
		{"**/*.ts", "src/deep/a.ts", true},
		{"**/*.ts", "src/deep/a.go", false},
		{"src/**/*.py", "src/a.py", true},
		{"src/**/*.py", "src/x/y/a.py", true},
		{"src/**/*.py", "other/x/a.py", false},
		{"src/*.py", "src/a.py", true},
		{"src/*.py", "src/x/a.py", false},
		{`src\**\*.py`, `src\x\a.py`, true},
		{"[", "a.go", false},
	}
	for _, c := range cases {
		if got := matchesGlobFilter(c.pattern, c.rel); got != c.want {
			t.Errorf("matchesGlobFilter(%q, %q) = %v, want %v", c.pattern, c.rel, got, c.want)
		}
	}
}

func TestFindFilesRecursiveGlob(t *testing.T) {
	dir := t.TempDir()
	for _, rel := range []string{"a.go", "src/b.go", "src/deep/c.go", "src/deep/d.txt"} {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("package x\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := findFilesHandler(map[string]any{"pattern": "**/*.go", "path": dir}, nil)
	if err != nil {
		t.Fatalf("findFilesHandler error: %v", err)
	}
	if out.(map[string]any)["count"] != 3 {
		t.Fatalf("count = %v, want 3 (%v)", out.(map[string]any)["count"], out)
	}
	out, err = findFilesHandler(map[string]any{"pattern": "src/**/*.go", "path": dir}, nil)
	if err != nil {
		t.Fatalf("findFilesHandler error: %v", err)
	}
	if out.(map[string]any)["count"] != 2 {
		t.Fatalf("count = %v, want 2 (%v)", out.(map[string]any)["count"], out)
	}
}

func TestSearchContentRecursiveGlobFilter(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "a.txt"), []byte("needle\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "b.go"), []byte("needle\n"), 0644); err != nil {
		t.Fatal(err)
	}
	out, err := searchContentHandler(map[string]any{"pattern": "needle", "path": dir, "glob": "**/*.txt"}, nil)
	if err != nil {
		t.Fatalf("searchContentHandler error: %v", err)
	}
	if out.(map[string]any)["count"] != 1 {
		t.Fatalf("count = %v, want 1 (%v)", out.(map[string]any)["count"], out)
	}
}

func TestSearchContentMissingPathReturnsError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	// A missing root previously returned count 0 with a nil error, so
	// a typo'd path looked like a search that found nothing.
	if _, err := searchContentHandler(map[string]any{"pattern": "needle", "path": missing}, nil); err == nil {
		t.Fatal("expected error for missing search path, got nil")
	}
}

func TestFindFilesMissingPathReturnsError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	if _, err := findFilesHandler(map[string]any{"pattern": "*.go", "path": missing}, nil); err == nil {
		t.Fatal("expected error for missing search path, got nil")
	}
}

func TestGetArgIntStrictParsing(t *testing.T) {
	cases := []struct {
		name string
		args map[string]any
		want int
	}{
		{"missing uses default", map[string]any{}, 100},
		{"integral float", map[string]any{"limit": float64(7)}, 7},
		{"negative float passes through for caller clamp", map[string]any{"limit": float64(-5)}, -5},
		{"fractional float uses default not truncation", map[string]any{"limit": float64(1.9)}, 100},
		{"NaN uses default", map[string]any{"limit": math.NaN()}, 100},
		{"positive infinity uses default", map[string]any{"limit": math.Inf(1)}, 100},
		{"negative infinity uses default", map[string]any{"limit": math.Inf(-1)}, 100},
		{"out of range float uses default", map[string]any{"limit": float64(1e30)}, 100},
		{"int passes through", map[string]any{"limit": 3}, 3},
		{"int64 passes through", map[string]any{"limit": int64(4)}, 4},
		{"numeric string", map[string]any{"limit": "10"}, 10},
		{"padded numeric string", map[string]any{"limit": " 7 "}, 7},
		{"negative string passes through", map[string]any{"limit": "-3"}, -3},
		{"trailing junk string uses default", map[string]any{"limit": "10abc"}, 100},
		{"fractional string uses default", map[string]any{"limit": "1.5"}, 100},
		{"non-numeric string uses default", map[string]any{"limit": "abc"}, 100},
		{"wrong type uses default", map[string]any{"limit": true}, 100},
	}
	for _, c := range cases {
		if got := getArgInt(c.args, "limit", 100); got != c.want {
			t.Errorf("%s: getArgInt = %d, want %d", c.name, got, c.want)
		}
	}
}

func TestSearchContentFractionalLimitUsesDefault(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("needle one\nneedle two\n"), 0644); err != nil {
		t.Fatal(err)
	}
	// A fractional limit previously truncated to 1 via int(1.9);
	// it now falls back to the default, so both matches return.
	out, err := searchContentHandler(map[string]any{"pattern": "needle", "path": dir, "limit": float64(1.9)}, nil)
	if err != nil {
		t.Fatalf("searchContentHandler error: %v", err)
	}
	if out.(map[string]any)["count"] != 2 {
		t.Fatalf("count = %v, want 2 (%v)", out.(map[string]any)["count"], out)
	}
	// An integral limit still limits exactly as before.
	out, err = searchContentHandler(map[string]any{"pattern": "needle", "path": dir, "limit": float64(1)}, nil)
	if err != nil {
		t.Fatalf("searchContentHandler error: %v", err)
	}
	if out.(map[string]any)["count"] != 1 {
		t.Fatalf("count = %v, want 1 (%v)", out.(map[string]any)["count"], out)
	}
}

func TestSearchContentLiteralBracket(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a [ bracket\n"), 0644); err != nil {
		t.Fatal(err)
	}
	out, err := searchContentHandler(map[string]any{"pattern": "[", "path": dir, "literal": "true"}, nil)
	if err != nil {
		t.Fatalf("literal search error: %v", err)
	}
	if out.(map[string]any)["count"] != 1 {
		t.Fatalf("count = %v, want 1", out.(map[string]any)["count"])
	}
}
