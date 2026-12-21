package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVFSWriteFileCopiesInput(t *testing.T) {
	vfs := NewVirtualFileSystem()
	input := []byte("hello")
	vfs.WriteFile("a.txt", input)
	input[0] = 'X'
	got, err := vfs.ReadFile("a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello" {
		t.Fatalf("ReadFile = %q, want %q (WriteFile must copy its input)", got, "hello")
	}
}

func TestVFSReadFileReturnsCopy(t *testing.T) {
	vfs := NewVirtualFileSystem()
	vfs.WriteFile("a.txt", []byte("hello"))
	first, err := vfs.ReadFile("a.txt")
	if err != nil {
		t.Fatal(err)
	}
	first[0] = 'X'
	second, err := vfs.ReadFile("a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(second) != "hello" {
		t.Fatalf("second ReadFile = %q, want %q (ReadFile must return a copy)", second, "hello")
	}
}

// TestVFSReusedHandleStaysDistinct covers the reused-handle chain: a
// slice returned by ReadFile is stored again under the same name, then
// mutated. The buffered file must keep the bytes as they were at the
// second WriteFile, not follow the later mutation.
func TestVFSReusedHandleStaysDistinct(t *testing.T) {
	vfs := NewVirtualFileSystem()
	vfs.WriteFile("a.txt", []byte("hello"))
	handle, err := vfs.ReadFile("a.txt")
	if err != nil {
		t.Fatal(err)
	}
	vfs.WriteFile("a.txt", handle)
	handle[0] = 'X'
	got, err := vfs.ReadFile("a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello" {
		t.Fatalf("ReadFile = %q, want %q after reused handle was mutated", got, "hello")
	}
}

func TestVFSReadFileRejectsOversizedDiskFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "big.txt")
	if err := os.WriteFile(p, []byte(strings.Repeat("a", MaxVFSFileBytes+1)), 0644); err != nil {
		t.Fatal(err)
	}
	vfs := NewVirtualFileSystem()
	if _, err := vfs.ReadFile(p); err == nil {
		t.Fatal("expected error for oversized disk file, got nil")
	}
}

func TestVFSReadFileSmallDiskFileAndFlush(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "disk.txt")
	if err := os.WriteFile(p, []byte("from disk"), 0644); err != nil {
		t.Fatal(err)
	}
	vfs := NewVirtualFileSystem()
	got, err := vfs.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "from disk" {
		t.Fatalf("ReadFile = %q, want %q", got, "from disk")
	}

	out := filepath.Join(dir, "out.txt")
	vfs.WriteFile(out, []byte("buffered"))
	if err := vfs.Flush(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "buffered" {
		t.Fatalf("flushed file = %q, want %q", data, "buffered")
	}
}
