package agent

import (
	"fmt"
	"io"
	"os"
	"sync"
)

// MaxVFSFileBytes caps a single file loaded from disk into the VFS,
// mirroring the 2 MiB caps in pkg/tools and pkg/repomap.
const MaxVFSFileBytes = 2 << 20 // 2 MiB

// VirtualFileSystem implements an in-memory change buffer.
type VirtualFileSystem struct {
	mu     sync.RWMutex
	files  map[string][]byte
}

func NewVirtualFileSystem() *VirtualFileSystem {
	return &VirtualFileSystem{
		files: make(map[string][]byte),
	}
}

// WriteFile writes a file to the VFS. The content is copied so a
// caller mutating its slice afterwards cannot corrupt the buffered file.
func (vfs *VirtualFileSystem) WriteFile(path string, content []byte) {
	vfs.mu.Lock()
	defer vfs.mu.Unlock()
	vfs.files[path] = append([]byte(nil), content...)
}

// ReadFile reads a file, falling back to the physical disk if not in VFS.
// A buffered hit returns a copy so the caller cannot mutate the buffer;
// the disk fallback is capped at MaxVFSFileBytes.
func (vfs *VirtualFileSystem) ReadFile(path string) ([]byte, error) {
	vfs.mu.RLock()
	content, ok := vfs.files[path]
	vfs.mu.RUnlock()

	if ok {
		return append([]byte(nil), content...), nil
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxVFSFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxVFSFileBytes {
		return nil, fmt.Errorf("file %s exceeds %d bytes", path, MaxVFSFileBytes)
	}
	return data, nil
}

// Flush writes all modified files to the physical disk.
func (vfs *VirtualFileSystem) Flush() error {
	vfs.mu.Lock()
	defer vfs.mu.Unlock()

	for path, content := range vfs.files {
		if err := os.WriteFile(path, content, 0644); err != nil {
			return fmt.Errorf("failed to flush %s: %w", path, err)
		}
		fmt.Printf("[hermes:vfs] Flushed: %s\n", path)
	}

	// Clear the buffer after flushing
	vfs.files = make(map[string][]byte)

	return nil
}
