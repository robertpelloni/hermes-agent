package repomap

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Options controls repo map generation.
type Options struct {
	BaseDir         string
	MaxFiles        int
	IncludeTests    bool
	MentionedFiles  []string
	MentionedIdents []string
}

// Result contains the generated repo map and metadata.
type Result struct {
	Map          string         `json:"map"`
	Files        []RankedFile   `json:"files"`
	Stats        Stats          `json:"stats"`
	RankedIdents map[string]int `json:"rankedIdents,omitempty"`
}

// RankedFile represents a file with its relevance rank.
type RankedFile struct {
	Path   string `json:"path"`
	Rank   int    `json:"rank"`
	Lines  int    `json:"lines"`
	Reason string `json:"reason"`
}

// Stats provides statistics about the repo map generation.
type Stats struct {
	TotalFiles   int `json:"totalFiles"`
	Included     int `json:"included"`
	Skipped      int `json:"skipped"`
	TotalLines   int `json:"totalLines"`
	MentionMatch int `json:"mentionMatch"`
}

// MaxFileBytes caps a single file loaded into memory during a walk.
const MaxFileBytes = 2 << 20 // 2 MiB

// DefaultIgnoredPatterns lists files/dirs commonly excluded from repo maps.
// Cache dirs are pruned at walk time: on a large tree, reading every
// cached/generated file just to rank the top few dominated the cost and
// stalled callers (foundation mode never printed its file list).
var DefaultIgnoredPatterns = map[string]bool{
	".git": true, "node_modules": true, ".venv": true, "venv": true,
	"__pycache__": true, ".next": true, "dist": true, "build": true,
	".pnpm": true, ".npm": true, "target": true, "vendor": true,
	".hermes": true, ".pi": true, ".jules": true, ".tormentnexus": true,
	".pytest_cache": true, ".pytest-cache": true, ".ruff_cache": true,
	".mypy_cache": true, ".cache": true, ".turbo": true, ".vite": true,
	"coverage": true, ".nyc_output": true,
	"uv.lock": true, "pnpm-lock.yaml": true, "package-lock.json": true,
}

// binaryExts are extensions whose bytes are never source text; reading
// them (up to MaxFileBytes each) wasted the walk without changing ranks.
var binaryExts = map[string]bool{
	".exe": true, ".dll": true, ".so": true, ".dylib": true,
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".ico": true,
	".woff": true, ".woff2": true, ".ttf": true, ".eot": true,
	".pdf": true, ".zip": true, ".gz": true, ".tar": true, ".7z": true,
	".mp3": true, ".wav": true, ".mp4": true, ".mov": true,
	".db": true, ".sqlite": true, ".sqlite3": true, ".bin": true,
	".dat": true, ".pyc": true, ".pyo": true, ".class": true,
	".jar": true, ".wasm": true, ".map": true,
}

// Generate creates a ranked repo map for context condensation.
func Generate(opts Options) (*Result, error) {
	if opts.BaseDir == "" {
		opts.BaseDir = "."
	}
	if opts.MaxFiles <= 0 {
		opts.MaxFiles = 40
	}

	baseDir, err := filepath.Abs(opts.BaseDir)
	if err != nil {
		return nil, fmt.Errorf("resolving base dir: %w", err)
	}

	var files []RankedFile
	mentionSet := make(map[string]bool)
	for _, f := range opts.MentionedFiles {
		mentionSet[strings.ToLower(filepath.Base(f))] = true
	}
	identSet := make(map[string]bool)
	for _, id := range opts.MentionedIdents {
		identSet[strings.ToLower(id)] = true
	}

	stats := Stats{}
	rankedIdents := make(map[string]int)

	walkFn := func(path string, d os.DirEntry, err error) error {
		if err != nil {
			// A failure at the root (for example a missing base
			// directory) must surface: returning nil here made Walk
			// report success with an empty map, so callers recorded
			// an empty repo map as if the tree were really empty.
			if path == baseDir {
				return err
			}
			return nil
		}
		if d.IsDir() {
			if DefaultIgnoredPatterns[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}

		stats.TotalFiles++

		// The ignore list names files as well as directories
		// (uv.lock, pnpm-lock.yaml, package-lock.json), but it was
		// only consulted for directories above, so lockfiles were
		// read, ranked, and spent the MaxFiles budget.
		if DefaultIgnoredPatterns[d.Name()] {
			stats.Skipped++
			return nil
		}

		relPath, err := filepath.Rel(baseDir, path)
		if err != nil {
			relPath = path
		}

		// Honor IncludeTests: the field was declared but never
		// consulted, so the default (false) still mapped every test
		// file and crowded the ranked result with files the caller
		// asked to leave out.
		if !opts.IncludeTests && isTestFile(relPath) {
			stats.Skipped++
			return nil
		}

		if binaryExts[strings.ToLower(filepath.Ext(path))] {
			stats.Skipped++
			return nil
		}

		info, err := d.Info()
		if err != nil || info.Size() > MaxFileBytes {
			stats.Skipped++
			return nil
		}

		// Rank never uses the line count (calculateRank keys on
		// path, mentions, and idents only), so do not open files
		// during the walk at all unless ident ranking needs the
		// bytes. Lines are counted afterwards for the kept files
		// only; opening every candidate dominated the walk and
		// stalled full-tree maps for minutes.
		var content []byte
		if len(identSet) > 0 {
			var err error
			content, err = os.ReadFile(path)
			if err != nil {
				stats.Skipped++
				return nil
			}
		}

		rank := calculateRank(relPath, 0, mentionSet, identSet, content)

		files = append(files, RankedFile{
			Path:   relPath,
			Rank:   rank,
			Reason: rankReason(rank, mentionSet, relPath),
		})
		return nil
	}

	if err := filepath.WalkDir(baseDir, walkFn); err != nil {
		return nil, fmt.Errorf("walking base dir: %w", err)
	}

	// Sort by rank descending
	sort.Slice(files, func(i, j int) bool {
		if files[i].Rank != files[j].Rank {
			return files[i].Rank > files[j].Rank
		}
		return files[i].Path < files[j].Path
	})

	// Apply max files limit
	if len(files) > opts.MaxFiles {
		files = files[:opts.MaxFiles]
	}

	// Count lines only for the files that survived the cut.
	for i := range files {
		if n, err := countLines(filepath.Join(baseDir, files[i].Path)); err == nil {
			files[i].Lines = n
		} else {
			files[i].Lines = 1
		}
	}

	stats.Included = len(files)
	for _, f := range files {
		stats.TotalLines += f.Lines
		if mentionSet[strings.ToLower(filepath.Base(f.Path))] {
			stats.MentionMatch++
		}
	}

	// Build the text map
	var mapBuilder strings.Builder
	mapBuilder.WriteString("repo map:\n")
	for _, f := range files {
		reasonStr := ""
		if f.Reason != "" {
			reasonStr = fmt.Sprintf(" // %s", f.Reason)
		}
		mapBuilder.WriteString(fmt.Sprintf("  %s (%d lines)%s\n", f.Path, f.Lines, reasonStr))
	}

	return &Result{
		Map:          mapBuilder.String(),
		Files:        files,
		Stats:        stats,
		RankedIdents: rankedIdents,
	}, nil
}

// countLines counts newline bytes without loading the whole file;
// an empty (or newline-free) file still reports 1, matching the
// previous ReadFile-based count.
func countLines(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 32*1024)
	count := 0
	for {
		chunk, err := r.ReadBytes('\n')
		for _, b := range chunk {
			if b == '\n' {
				count++
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, err
		}
	}
	if count == 0 {
		count = 1
	}
	return count, nil
}

// isTestFile reports whether relPath looks like a test file, by
// directory (test/tests/__tests__ at any depth) or by the naming
// conventions of the languages this map covers: Go _test.go, Python
// test_*.py and *_test.py, and JS/TS *.test.* / *.spec.* files.
func isTestFile(relPath string) bool {
	slash := strings.ToLower(filepath.ToSlash(relPath))
	for _, seg := range strings.Split(slash, "/") {
		if seg == "test" || seg == "tests" || seg == "__tests__" {
			return true
		}
	}
	base := path.Base(slash)
	return (strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py")) ||
		strings.Contains(base, "_test.") ||
		strings.Contains(base, ".test.") ||
		strings.Contains(base, ".spec.")
}

func calculateRank(relPath string, lineCount int, mentionSet, identSet map[string]bool, content []byte) int {
	rank := 0

	// Prioritize mentioned files
	base := strings.ToLower(filepath.Base(relPath))
	if mentionSet[base] {
		rank += 1000
	}

	// Shallow paths get higher rank (more likely to be entry points)
	depth := len(strings.Split(relPath, string(filepath.Separator)))
	rank += max(50-depth*5, 0)

	// Root-level files (README, config, etc.)
	if depth <= 2 {
		rank += 30
	}

	// Important config files
	lower := strings.ToLower(relPath)
	if strings.Contains(lower, "readme") || strings.Contains(lower, "license") {
		rank += 20
	}
	if strings.Contains(lower, "package.json") || strings.Contains(lower, "go.mod") ||
		strings.Contains(lower, "pyproject.toml") || strings.Contains(lower, "cargo.toml") {
		rank += 25
	}

	// Main entry points
	if strings.Contains(lower, "main.") || strings.Contains(lower, "cli.") || strings.Contains(lower, "index.") {
		rank += 15
	}

	// Ident search (simple, matches exact bytes)
	if len(identSet) > 0 {
		for ident := range identSet {
			if strings.Contains(strings.ToLower(string(content)), ident) {
				rank += 50
				break
			}
		}
	}

	return rank
}

func rankReason(rank int, mentionSet map[string]bool, relPath string) string {
	switch {
	case rank >= 1000:
		return "mentioned file"
	case rank >= 50:
		return "high relevance"
	case rank >= 20:
		return "project root or config"
	case rank > 0:
		return "supporting file"
	default:
		return ""
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
