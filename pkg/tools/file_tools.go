package tools

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/robertpelloni/hermes-agent/pkg/toolregistry"
)

const maxFileReadBytes = 2 << 20 // 2 MiB

const maxFileWriteBytes = 2 << 20 // 2 MiB, mirrors the read cap

func readFileCapped(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFileReadBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileReadBytes {
		return nil, fmt.Errorf("file exceeds %d bytes", maxFileReadBytes)
	}
	return data, nil
}

func init() {
	// Register read_file
	toolregistry.Global().Register(&toolregistry.Tool{
		Name:        "read_file",
		Description: "Read the entire contents of a file. Returns a string. If the file does not exist an error is returned.",
		Category:    "file",
		Parameters: map[string]any{
			"path": map[string]string{"type": "string", "description": "Path to the file to read"},
		},
		Handler: readFileHandler,
		Native:  true,
	})

	// Register write_file
	toolregistry.Global().Register(&toolregistry.Tool{
		Name:        "write_file",
		Description: "Write a string to a file, optionally creating parent directories.",
		Category:    "file",
		Parameters: map[string]any{
			"path":    map[string]string{"type": "string", "description": "Path to write"},
			"content": map[string]string{"type": "string", "description": "File content"},
			"mode":    map[string]string{"type": "string", "description": "File mode (e.g., '0644'), optional"},
		},
		Handler: writeFileHandler,
		Native:  true,
	})
}

func readFileHandler(args map[string]any, _ map[string]any) (any, error) {
	pRaw, ok := args["path"]
	if !ok {
		return nil, fmt.Errorf("missing 'path' argument")
	}
	pathStr, ok := pRaw.(string)
	if !ok {
		return nil, fmt.Errorf("'path' must be a string")
	}
	absPath := filepath.Clean(pathStr)
	data, err := readFileCapped(absPath)
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

func writeFileHandler(args map[string]any, _ map[string]any) (any, error) {
	pRaw, ok := args["path"]
	if !ok {
		return nil, fmt.Errorf("missing 'path' argument")
	}
	pathStr, ok := pRaw.(string)
	if !ok {
		return nil, fmt.Errorf("'path' must be a string")
	}
	cRaw, ok := args["content"]
	if !ok {
		return nil, fmt.Errorf("missing 'content' argument")
	}
	content, ok := cRaw.(string)
	if !ok {
		return nil, fmt.Errorf("'content' must be a string")
	}

	if len(content) > maxFileWriteBytes {
		return nil, fmt.Errorf("content exceeds %d bytes", maxFileWriteBytes)
	}

	mode := os.FileMode(0644)
	if modeRaw, ok := args["mode"]; ok {
		modeStr, ok := modeRaw.(string)
		if !ok {
			return nil, fmt.Errorf("'mode' must be a string")
		}
		parsed, err := parseIntMode(modeStr)
		if err != nil {
			return nil, fmt.Errorf("invalid 'mode': %w", err)
		}
		mode = os.FileMode(parsed)
	}

	absPath := filepath.Clean(pathStr)
	if err := os.MkdirAll(filepath.Dir(absPath), 0755); err != nil {
		return nil, err
	}

	if err := os.WriteFile(absPath, []byte(content), mode); err != nil {
		return nil, err
	}
	return fmt.Sprintf("wrote %d bytes to %s", len(content), absPath), nil
}

// parseIntMode parses a permission string like "0644" or "755" into a uint32.
// Only permission bits (0000-0777) are accepted; setuid, setgid, and sticky
// bits are rejected so a model-supplied mode cannot create privileged files.
func parseIntMode(s string) (uint32, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty mode string")
	}
	var val uint32
	for _, c := range s {
		if c < '0' || c > '7' {
			return 0, fmt.Errorf("invalid octal digit '%c' in mode %q", c, s)
		}
		val = (val << 3) | uint32(c-'0')
		if val > 0777 {
			return 0, fmt.Errorf("mode %q exceeds 0777", s)
		}
	}
	return val, nil
}
