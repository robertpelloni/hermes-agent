package tools

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/robertpelloni/hermes-agent/pkg/toolregistry"
)

func init() {
	toolregistry.Global().Register(&toolregistry.Tool{
		Name:        "search_content",
		Description: "Search file contents for a pattern. Returns matching file paths with line numbers and context.",
		Category:    "file",
		Parameters: map[string]any{
			"pattern":    map[string]string{"type": "string", "description": "The regex or literal pattern to search for"},
			"path":       map[string]string{"type": "string", "description": "Directory or file to search (default: current dir)"},
			"glob":       map[string]string{"type": "string", "description": "File glob filter (e.g., '*.go', '**/*.ts')"},
			"ignoreCase": map[string]string{"type": "string", "description": "Case-insensitive search ('true' or 'false')"},
			"literal":    map[string]string{"type": "string", "description": "Treat pattern as literal string ('true' or 'false')"},
			"context":    map[string]string{"type": "string", "description": "Number of context lines to show before and after each match"},
			"limit":      map[string]string{"type": "string", "description": "Maximum number of matches to return"},
		},
		Handler: searchContentHandler,
		Native:  true,
	})

	toolregistry.Global().Register(&toolregistry.Tool{
		Name:        "find_files",
		Description: "Find files by glob pattern. Supports wildcards: '*.go', '**/*.ts', 'src/**/*.py'.",
		Category:    "file",
		Parameters: map[string]any{
			"pattern": map[string]string{"type": "string", "description": "Glob pattern to search for"},
			"path":    map[string]string{"type": "string", "description": "Base directory to search (default: current dir)"},
			"limit":   map[string]string{"type": "string", "description": "Maximum number of results"},
		},
		Handler: findFilesHandler,
		Native:  true,
	})

	toolregistry.Global().Register(&toolregistry.Tool{
		Name:        "list_directory",
		Description: "List contents of a directory. Returns entries sorted with size and modification time.",
		Category:    "file",
		Parameters: map[string]any{
			"path":  map[string]string{"type": "string", "description": "Directory path to list (default: current dir)"},
			"limit": map[string]string{"type": "string", "description": "Maximum number of entries"},
		},
		Handler: listDirectoryHandler,
		Native:  true,
	})

	toolregistry.Global().Register(&toolregistry.Tool{
		Name:        "edit_file",
		Description: "Apply a targeted search-replace edit to a file. The 'old' string must match a unique region in the file.",
		Category:    "file",
		Parameters: map[string]any{
			"path":    map[string]string{"type": "string", "description": "Path to the file to edit"},
			"old":     map[string]string{"type": "string", "description": "Exact text to replace (must be unique)"},
			"new":     map[string]string{"type": "string", "description": "Replacement text"},
		},
		Handler: editFileHandler,
		Native:  true,
	})
}

// searchContentHandler searches file contents for a pattern.
func searchContentHandler(args map[string]any, _ map[string]any) (any, error) {
	pattern := getArgStr(args, "pattern")
	if pattern == "" {
		return nil, fmt.Errorf("missing 'pattern' argument")
	}

	searchDir := getArgStr(args, "path")
	if searchDir == "" {
		searchDir = "."
	}

	globFilter := getArgStr(args, "glob")
	ignoreCase := getArgStr(args, "ignoreCase") == "true"
	isLiteral := getArgStr(args, "literal") == "true"
	contextLines := getArgInt(args, "context", 0)
	if contextLines < 0 {
		contextLines = 0
	}
	if contextLines > 20 {
		contextLines = 20
	}
	limit := getArgInt(args, "limit", 100)
	if limit < 1 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}

	pat := pattern
	if isLiteral {
		pat = regexp.QuoteMeta(pattern)
	}
	if ignoreCase {
		pat = "(?i)" + pat
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return nil, fmt.Errorf("invalid 'pattern' regex: %w", err)
	}

	type match struct {
		Path       string `json:"path"`
		Line       int    `json:"line"`
		LineContent string `json:"lineContent"`
		ContextBefore []string `json:"contextBefore,omitempty"`
		ContextAfter  []string `json:"contextAfter,omitempty"`
	}

	results := make([]match, 0)
	matchCount := 0

	err = filepath.Walk(searchDir, func(filePath string, info os.FileInfo, err error) error {
		if err != nil {
			// A failure at the root (for example a missing search
			// directory) must surface: returning nil here made Walk
			// report success with zero matches, so a typo'd path
			// looked like a search that simply found nothing.
			// Per-entry failures below the root still skip that entry.
			if filepath.Clean(filePath) == filepath.Clean(searchDir) {
				return err
			}
			return nil
		}
		if info.IsDir() {
			if info.Name() == ".git" || info.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}

		relPath, _ := filepath.Rel(searchDir, filePath)
		if globFilter != "" && !matchesGlobFilter(globFilter, relPath) {
			return nil
		}

		// Skip binary files
		ext := strings.ToLower(filepath.Ext(filePath))
		if ext == ".exe" || ext == ".dll" || ext == ".so" || ext == ".dylib" || ext == ".bin" || ext == ".png" || ext == ".jpg" || ext == ".ico" {
			return nil
		}

		f, err := os.Open(filePath)
		if err != nil {
			return nil
		}

		// Stream the file instead of loading it whole: keep only the
		// trailing context window and matches still awaiting after-context.
		// Per-file results merge only on a clean scan, as before.
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

		remaining := limit - matchCount
		fileResults := make([]match, 0)
		pending := make([]int, 0)
		prev := make([]string, 0, contextLines)
		fileMatches := 0
		lineNum := 0

		for scanner.Scan() {
			line := scanner.Text()

			stillPending := pending[:0]
			for _, idx := range pending {
				if len(fileResults[idx].ContextAfter) < contextLines {
					fileResults[idx].ContextAfter = append(fileResults[idx].ContextAfter, line)
				}
				if len(fileResults[idx].ContextAfter) < contextLines {
					stillPending = append(stillPending, idx)
				}
			}
			pending = stillPending

			if fileMatches < remaining && re.MatchString(line) {
				before := make([]string, len(prev))
				copy(before, prev)
				fileResults = append(fileResults, match{
					Path:          relPath,
					Line:          lineNum + 1,
					LineContent:   strings.TrimSpace(line),
					ContextBefore: before,
					ContextAfter:  make([]string, 0, contextLines),
				})
				if contextLines > 0 {
					pending = append(pending, len(fileResults)-1)
				}
				fileMatches++
			}

			if contextLines > 0 {
				prev = append(prev, line)
				if len(prev) > contextLines {
					prev = prev[len(prev)-contextLines:]
				}
			}
			lineNum++

			if fileMatches >= remaining && len(pending) == 0 {
				break
			}
		}
		scanErr := scanner.Err()
		_ = f.Close()
		if scanErr != nil {
			return nil
		}

		results = append(results, fileResults...)
		matchCount += fileMatches
		if matchCount >= limit {
			return filepath.SkipAll
		}

		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("search error: %w", err)
	}

	return map[string]any{
		"pattern": pattern,
		"matches": results,
		"count":   len(results),
		"limitReached": matchCount >= limit,
	}, nil
}

// findFilesHandler finds files by glob pattern.
func findFilesHandler(args map[string]any, _ map[string]any) (any, error) {
	pattern := getArgStr(args, "pattern")
	if pattern == "" {
		return nil, fmt.Errorf("missing 'pattern' argument")
	}

	searchDir := getArgStr(args, "path")
	if searchDir == "" {
		searchDir = "."
	}

	limit := getArgInt(args, "limit", 1000)
	if limit < 1 {
		limit = 1000
	}
	if limit > 10000 {
		limit = 10000
	}

	files := make([]string, 0)
	count := 0

	err := filepath.Walk(searchDir, func(filePath string, info os.FileInfo, err error) error {
		if err != nil {
			// Same root-failure rule as searchContentHandler: a
			// missing search directory is an error, not an empty
			// result set.
			if filepath.Clean(filePath) == filepath.Clean(searchDir) {
				return err
			}
			return nil
		}
		if info.IsDir() {
			if info.Name() == ".git" || info.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}

		relPath, _ := filepath.Rel(searchDir, filePath)
		matched := matchesGlobFilter(pattern, relPath)
		if matched {
			files = append(files, relPath)
			count++
			if count >= limit {
				return filepath.SkipAll
			}
		}
		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("find error: %w", err)
	}

	return map[string]any{
		"pattern": pattern,
		"files":   files,
		"count":   len(files),
		"limitReached": count >= limit,
	}, nil
}

// listDirectoryHandler lists directory contents.
func listDirectoryHandler(args map[string]any, _ map[string]any) (any, error) {
	dirPath := getArgStr(args, "path")
	if dirPath == "" {
		dirPath = "."
	}

	limit := getArgInt(args, "limit", 200)
	if limit < 1 {
		limit = 200
	}
	if limit > 10000 {
		limit = 10000
	}

	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read directory %s: %w", dirPath, err)
	}

	type entry struct {
		Name    string `json:"name"`
		IsDir   bool   `json:"isDir"`
		Size    int64  `json:"size,omitempty"`
		ModTime string `json:"modTime,omitempty"`
	}

	result := make([]entry, 0, min(len(entries), limit))
	for i, e := range entries {
		if i >= limit {
			break
		}
		info, err := e.Info()
		ent := entry{Name: e.Name(), IsDir: e.IsDir()}
		if err == nil {
			ent.Size = info.Size()
			ent.ModTime = info.ModTime().Format("Jan _2 15:04")
		}
		result = append(result, ent)
	}

	return map[string]any{
		"directory": dirPath,
		"entries":   result,
		"count":     len(result),
		"total":     len(entries),
		"truncated": len(entries) > limit,
	}, nil
}

// editFileHandler applies a search-replace edit to a file.
func editFileHandler(args map[string]any, _ map[string]any) (any, error) {
	filePath := getArgStr(args, "path")
	if filePath == "" {
		return nil, fmt.Errorf("missing 'path' argument")
	}

	oldText := getArgStr(args, "old")
	if oldText == "" {
		return nil, fmt.Errorf("missing 'old' argument")
	}

	newText := getArgStr(args, "new")

	// Read the file
	data, err := readFileCapped(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file %s: %w", filePath, err)
	}

	content := string(data)

	// Count occurrences
	count := strings.Count(content, oldText)
	if count == 0 {
		return nil, fmt.Errorf("text not found in %s", filePath)
	}
	if count > 1 {
		return nil, fmt.Errorf("text found %d times in %s (must be unique)", count, filePath)
	}

	// Apply replacement
	newContent := strings.Replace(content, oldText, newText, 1)
	if len(newContent) > maxFileWriteBytes {
		return nil, fmt.Errorf("edited content exceeds %d bytes", maxFileWriteBytes)
	}

	// Write back
	if err := os.WriteFile(filePath, []byte(newContent), 0644); err != nil {
		return nil, fmt.Errorf("failed to write file %s: %w", filePath, err)
	}

	return map[string]any{
		"path":    filePath,
		"oldSize": len(content),
		"newSize": len(newContent),
		"diff":    fmt.Sprintf("%d bytes replaced", len(oldText)),
	}, nil
}

// matchesGlobFilter reports whether relPath matches a glob filter.
// A pattern with no separator matches the file name at any depth
// (the previous behavior); a pattern with separators matches the
// slash-normalized relative path, where a "**" segment matches zero
// or more path segments. filepath.Match alone cannot do this: it
// treats "**" as two ordinary wildcards and uses the OS separator,
// so the advertised patterns "**/*.ts" and "src/**/*.py" never
// matched a nested file (and on Windows never matched at all).
func matchesGlobFilter(pattern, relPath string) bool {
	pat := strings.ReplaceAll(pattern, "\\", "/")
	name := strings.ReplaceAll(relPath, "\\", "/")
	if !strings.Contains(pat, "/") {
		base := name[strings.LastIndex(name, "/")+1:]
		matched, err := path.Match(pat, base)
		return err == nil && matched
	}
	return matchPathSegments(strings.Split(pat, "/"), strings.Split(name, "/"))
}

// matchPathSegments matches glob pattern segments against path
// segments; "**" consumes zero or more whole segments and every
// other segment must match exactly one segment via path.Match.
func matchPathSegments(patSegs, nameSegs []string) bool {
	if len(patSegs) == 0 {
		return len(nameSegs) == 0
	}
	if patSegs[0] == "**" {
		if matchPathSegments(patSegs[1:], nameSegs) {
			return true
		}
		return len(nameSegs) > 0 && matchPathSegments(patSegs, nameSegs[1:])
	}
	if len(nameSegs) == 0 {
		return false
	}
	matched, err := path.Match(patSegs[0], nameSegs[0])
	if err != nil || !matched {
		return false
	}
	return matchPathSegments(patSegs[1:], nameSegs[1:])
}

// Helper functions

func getArgStr(args map[string]any, key string) string {
	if v, ok := args[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// getArgInt reads an integer tool argument, falling back to def
// when the argument is absent or not a valid integer. A float must
// be finite, integral, and in int range: the previous int(val)
// conversion silently truncated 1.9 to 1 and turned NaN/Inf into
// implementation-defined values, so a malformed limit quietly
// behaved like a different valid one. A string must parse in full
// ("10abc" previously yielded 10 via Sscanf). Integral values,
// including negatives, pass through unchanged; callers clamp them
// to their documented ranges as before.
func getArgInt(args map[string]any, key string, def int) int {
	v, ok := args[key]
	if !ok {
		return def
	}
	switch val := v.(type) {
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) || val != math.Trunc(val) {
			return def
		}
		if val >= 9223372036854775808.0 || val < -9223372036854775808.0 {
			return def
		}
		return int(val)
	case int:
		return val
	case int64:
		return int(val)
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(val))
		if err != nil {
			return def
		}
		return n
	}
	return def
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
