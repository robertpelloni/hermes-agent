package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadFileHandlerSmallFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(p, []byte("hello\n"), 0644); err != nil {
		t.Fatal(err)
	}
	out, err := readFileHandler(map[string]any{"path": p}, nil)
	if err != nil {
		t.Fatalf("readFileHandler error: %v", err)
	}
	if out != "hello\n" {
		t.Fatalf("out = %v, want %q", out, "hello\n")
	}
}

func TestReadFileHandlerRejectsOversizedFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "big.txt")
	big := strings.Repeat("a", maxFileReadBytes+1)
	if err := os.WriteFile(p, []byte(big), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := readFileHandler(map[string]any{"path": p}, nil); err == nil {
		t.Fatal("expected error for oversized file, got nil")
	}
}

func TestEditFileHandlerRejectsOversizedFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "big.txt")
	big := strings.Repeat("a", maxFileReadBytes+1) + "UNIQUE"
	if err := os.WriteFile(p, []byte(big), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := editFileHandler(map[string]any{"path": p, "old": "UNIQUE", "new": "b"}, nil); err == nil {
		t.Fatal("expected error for oversized file, got nil")
	}
}

func TestWriteFileHandlerSmallFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sub", "a.txt")
	out, err := writeFileHandler(map[string]any{"path": p, "content": "hello\n"}, nil)
	if err != nil {
		t.Fatalf("writeFileHandler error: %v", err)
	}
	_ = out
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello\n" {
		t.Fatalf("content = %q, want %q", string(data), "hello\n")
	}
}

func TestWriteFileHandlerRejectsOversizedContent(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "big.txt")
	big := strings.Repeat("a", maxFileWriteBytes+1)
	if _, err := writeFileHandler(map[string]any{"path": p, "content": big}, nil); err == nil {
		t.Fatal("expected error for oversized content, got nil")
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("oversized write must not create the file, stat err = %v", err)
	}
}

func TestWriteFileHandlerRejectsInvalidMode(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt")
	cases := []map[string]any{
		{"path": p, "content": "x", "mode": "999"},
		{"path": p, "content": "x", "mode": "4755"},
		{"path": p, "content": "x", "mode": "7777"},
		{"path": p, "content": "x", "mode": 644},
		{"path": p, "content": "x", "mode": ""},
	}
	for i, args := range cases {
		if _, err := writeFileHandler(args, nil); err == nil {
			t.Errorf("case %d (%v): expected error, got nil", i, args)
		}
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("invalid-mode write must not create the file, stat err = %v", err)
	}
}

func TestParseIntMode(t *testing.T) {
	valid := map[string]uint32{"0": 0, "00": 0, "644": 0644, "0644": 0644, "755": 0755, "0777": 0777, " 644 ": 0644}
	for in, want := range valid {
		got, err := parseIntMode(in)
		if err != nil || got != want {
			t.Errorf("parseIntMode(%q) = (%d, %v), want (%d, nil)", in, got, err, want)
		}
	}
	for _, in := range []string{"", "8", "999", "4755", "7777", "1000", "07777"} {
		if _, err := parseIntMode(in); err == nil {
			t.Errorf("parseIntMode(%q): expected error, got nil", in)
		}
	}
}

func TestEditFileHandlerRejectsOversizedResult(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(p, []byte("x\n"), 0644); err != nil {
		t.Fatal(err)
	}
	big := strings.Repeat("a", maxFileWriteBytes+1)
	if _, err := editFileHandler(map[string]any{"path": p, "old": "x", "new": big}, nil); err == nil {
		t.Fatal("expected error for oversized edit result, got nil")
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "x\n" {
		t.Fatalf("oversized edit must not change the file, content = %q", string(data))
	}
}

func TestEditFileHandlerSmallFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(p, []byte("hello world\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := editFileHandler(map[string]any{"path": p, "old": "world", "new": "there"}, nil); err != nil {
		t.Fatalf("editFileHandler error: %v", err)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello there\n" {
		t.Fatalf("content = %q, want %q", string(data), "hello there\n")
	}
}
