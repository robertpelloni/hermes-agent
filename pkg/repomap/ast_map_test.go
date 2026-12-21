package repomap

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateASTMap(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "repomap-test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	testFile := filepath.Join(tempDir, "test.go")
	testContent := []byte(`
package test

func MyFunction() {
}

type MyStruct struct {
}
`)
	if err := os.WriteFile(testFile, testContent, 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	res, err := GenerateASTMap(tempDir, []string{"test.go"})
	if err != nil {
		t.Fatalf("GenerateASTMap returned error: %v", err)
	}

	if !strings.Contains(res, "func MyFunction") {
		t.Errorf("Expected output to contain 'func MyFunction', got: %s", res)
	}
	if !strings.Contains(res, "type MyStruct") {
		t.Errorf("Expected output to contain 'type MyStruct', got: %s", res)
	}
}

func TestGenerateSkipsOversizedFile(t *testing.T) {
	dir := t.TempDir()
	big := make([]byte, MaxFileBytes+1)
	for i := range big {
		big[i] = 'a'
	}
	if err := os.WriteFile(filepath.Join(dir, "big.txt"), big, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "small.txt"), []byte("hello\n"), 0644); err != nil {
		t.Fatal(err)
	}
	res, err := Generate(Options{BaseDir: dir, MaxFiles: 10})
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.Skipped != 1 || res.Stats.Included != 1 {
		t.Fatalf("skipped=%d included=%d, want 1/1", res.Stats.Skipped, res.Stats.Included)
	}
}

func TestGenerateMissingBaseDirReturnsError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	if _, err := Generate(Options{BaseDir: missing, MaxFiles: 10}); err == nil {
		t.Fatal("Generate on a missing base dir returned nil error (empty success)")
	}
}

func TestGenerateASTMapSkipsEscapingPath(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "inside")
	if err := os.MkdirAll(inside, 0755); err != nil {
		t.Fatal(err)
	}
	outside := "package outside\n\nfunc OutsideSecret() {}\n"
	if err := os.WriteFile(filepath.Join(root, "outside.go"), []byte(outside), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inside, "ok.go"), []byte("package inside\n\nfunc InsideOK() {}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	res, err := GenerateASTMap(inside, []string{"../outside.go", "ok.go"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res, "OutsideSecret") {
		t.Fatalf("escaping path was summarized: %s", res)
	}
	if !strings.Contains(res, "InsideOK") {
		t.Fatalf("inside file missing from map: %s", res)
	}
}

func TestGenerateExcludesTestsByDefault(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"main.go":         "package main\n",
		"main_test.go":    "package main\n",
		"test_util.py":    "x = 1\n",
		"util_test.py":    "x = 1\n",
		"app.test.ts":     "export {}\n",
		"app.spec.ts":     "export {}\n",
		"tests/helper.go": "package tests\n",
	}
	for name, content := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	res, err := Generate(Options{BaseDir: dir, MaxFiles: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 1 || res.Files[0].Path != "main.go" {
		t.Fatalf("default Generate included test files: %+v", res.Files)
	}
	if res.Stats.Skipped != 6 {
		t.Fatalf("skipped=%d, want 6 test files skipped", res.Stats.Skipped)
	}
}

func TestGenerateSkipsIgnoredFiles(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"main.go":           "package main\n",
		"uv.lock":           "version = 1\n",
		"pnpm-lock.yaml":    "lockfileVersion: '9.0'\n",
		"package-lock.json": "{}\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	res, err := Generate(Options{BaseDir: dir, MaxFiles: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 1 || res.Files[0].Path != "main.go" {
		t.Fatalf("Generate included ignored files: %+v", res.Files)
	}
	if res.Stats.Skipped != 3 {
		t.Fatalf("skipped=%d, want 3 ignored files skipped", res.Stats.Skipped)
	}
	for _, name := range []string{"uv.lock", "pnpm-lock.yaml", "package-lock.json"} {
		if strings.Contains(res.Map, name) {
			t.Fatalf("repo map contains ignored file %q: %s", name, res.Map)
		}
	}
}

func TestGenerateIncludeTestsKeepsTests(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{"main.go": "package main\n", "main_test.go": "package main\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	res, err := Generate(Options{BaseDir: dir, MaxFiles: 20, IncludeTests: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 2 {
		t.Fatalf("IncludeTests=true included %d files, want 2: %+v", len(res.Files), res.Files)
	}
}

func TestIsTestFile(t *testing.T) {
	for _, p := range []string{"a_test.go", "test_a.py", "a_test.py", "a.test.ts", "a.spec.js", "tests/a.go", "x/__tests__/a.ts", "TEST_A.PY"} {
		if !isTestFile(p) {
			t.Errorf("isTestFile(%q) = false, want true", p)
		}
	}
	for _, p := range []string{"main.go", "contest.go", "latest.py", "testament.go", "test_util.go", "src/app.ts"} {
		if isTestFile(p) {
			t.Errorf("isTestFile(%q) = true, want false", p)
		}
	}
}

func TestGenerateSkipsCacheDirsAndBinaryFiles(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"main.go":               "package main\n",
		".ruff_cache/junk.py":   "x = 1\n",
		".pytest_cache/junk.py": "x = 1\n",
		"data.db":               "not source\n",
		"archive.zip":           "not source\n",
	}
	for name, content := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	res, err := Generate(Options{BaseDir: dir, MaxFiles: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 1 || res.Files[0].Path != "main.go" {
		t.Fatalf("Generate included cache/binary files: %+v", res.Files)
	}
	for _, name := range []string{"junk.py", "data.db", "archive.zip"} {
		if strings.Contains(res.Map, name) {
			t.Fatalf("repo map contains skipped file %q: %s", name, res.Map)
		}
	}
}

func TestGenerateIdentMatchStillRanks(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.go"), []byte("package b\n// needlefunc lives here\n"), 0644); err != nil {
		t.Fatal(err)
	}
	res, err := Generate(Options{BaseDir: dir, MaxFiles: 20, MentionedIdents: []string{"needlefunc"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 2 || res.Files[0].Path != "b.go" {
		t.Fatalf("ident match did not rank first: %+v", res.Files)
	}
}

func TestGenerateASTMapSkipsOversizedFile(t *testing.T) {
	dir := t.TempDir()
	big := make([]byte, MaxFileBytes+1)
	for i := range big {
		big[i] = 'a'
	}
	if err := os.WriteFile(filepath.Join(dir, "big.go"), big, 0644); err != nil {
		t.Fatal(err)
	}
	res, err := GenerateASTMap(dir, []string{"big.go"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res, "big.go") {
		t.Fatalf("oversized file should be skipped, got: %s", res)
	}
}
