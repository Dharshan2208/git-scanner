package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	// DefaultEntropyThreshold is the Shannon entropy cutoff for unknown high-entropy tokens.
	DefaultEntropyThreshold = 5.0
	// IgnoreFileName is the repository-level ignore file supported by git-scanner.
	IgnoreFileName = ".gitscannerignore"
)

// Config holds all scan execution, filtering, detection, and output settings.
type Config struct {
	LocalPath        string
	RepoURL          string
	History          bool
	OutputFile       string
	Format           string
	FailOnFindings   bool
	SignaturesFile   string
	EntropyThreshold float64
	Workers          int
	Extensions       map[string]bool
	SkipDirs         map[string]bool
	SkipFiles        map[string]bool
	ExcludePatterns  []string
}

// DefaultExtensions returns the default file extensions scanned by git-scanner.
func DefaultExtensions() map[string]bool {
	return map[string]bool{
		".go":         true,
		".js":         true,
		".jsx":        true,
		".ts":         true,
		".tsx":        true,
		".py":         true,
		".rb":         true,
		".php":        true,
		".java":       true,
		".rs":         true,
		".c":          true,
		".sh":         true,
		".bash":       true,
		".zsh":        true,
		".ps1":        true,
		".env":        true,
		".json":       true,
		".yaml":       true,
		".yml":        true,
		".toml":       true,
		".ini":        true,
		".cfg":        true,
		".conf":       true,
		".properties": true,
		".xml":        true,
		".sql":        true,
		".tf":         true,
		".tfvars":     true,
		".pem":        true,
		".key":        true,
		".txt":        true,
	}
}

// DefaultSkipDirs returns directory names excluded by default.
func DefaultSkipDirs() map[string]bool {
	return map[string]bool{
		".git":         true,
		"node_modules": true,
		"vendor":       true,
		"dist":         true,
		"build":        true,
		"temp":         true,
		".venv":        true,
		"venv":         true,
		"__pycache__":  true,
		"target":       true,
		".next":        true,
	}
}

// DefaultSkipFiles returns file names excluded by default.
func DefaultSkipFiles() map[string]bool {
	return map[string]bool{
		"package-lock.json": true,
		"yarn.lock":         true,
		"pnpm-lock.yaml":    true,
		"go.sum":            true,
		"composer.lock":     true,
		".DS_Store":         true,
	}
}

// Default returns a Config populated with sensible defaults.
func Default() Config {
	return Config{
		Format:           "markdown",
		EntropyThreshold: DefaultEntropyThreshold,
		Workers:          runtime.NumCPU(),
		Extensions:       DefaultExtensions(),
		SkipDirs:         DefaultSkipDirs(),
		SkipFiles:        DefaultSkipFiles(),
	}
}

// Validate checks configuration invariants and returns the resolved input target.
func (c *Config) Validate() (string, error) {
	if c.RepoURL != "" && c.LocalPath != "" {
		return "", fmt.Errorf("cannot specify both --repo and --local")
	}

	var input string
	switch {
	case c.RepoURL != "":
		input = c.RepoURL
	case c.LocalPath != "":
		input = c.LocalPath
	default:
		return "", fmt.Errorf("provide --local <path> or --repo <url>")
	}

	if c.Workers < 0 {
		return "", fmt.Errorf("workers must be positive, got %d", c.Workers)
	}
	if c.EntropyThreshold < 0 || c.EntropyThreshold > 8 {
		return "", fmt.Errorf("entropy threshold must be between 0 and 8, got %v", c.EntropyThreshold)
	}

	return input, nil
}

// ParseExtensions converts raw extension strings (e.g. "go, .py") into a lookup set.
func ParseExtensions(exts []string) map[string]bool {
	out := make(map[string]bool, len(exts))
	for _, raw := range exts {
		for _, part := range strings.Split(raw, ",") {
			ext := strings.ToLower(strings.TrimSpace(part))
			if ext == "" {
				continue
			}
			if !strings.HasPrefix(ext, ".") {
				ext = "." + ext
			}
			out[ext] = true
		}
	}
	return out
}

// LoadIgnoreFile reads .gitscannerignore from root if present and returns patterns.
// Missing .gitscannerignore returns (nil, nil).
func LoadIgnoreFile(root string) ([]string, error) {
	path := filepath.Join(root, IgnoreFileName)
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	var patterns []string
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		patterns = append(patterns, line)
	}
	if err := s.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return patterns, nil
}

// ShouldExclude reports whether a slash-normalized relative path matches any ignore pattern.
func ShouldExclude(relPath string, patterns []string) bool {
	if len(patterns) == 0 {
		return false
	}

	norm := filepath.ToSlash(strings.TrimPrefix(relPath, "./"))
	base := filepath.Base(norm)
	segments := strings.Split(norm, "/")

	for _, raw := range patterns {
		pat := filepath.ToSlash(strings.TrimSpace(raw))
		if pat == "" {
			continue
		}
		pat = strings.TrimPrefix(pat, "./")
		pat = strings.TrimSuffix(pat, "/")

		// Direct path or directory prefix match (e.g. "fixtures" or "test/fixtures").
		if norm == pat || strings.HasPrefix(norm, pat+"/") {
			return true
		}

		// Segment match when pattern has no slash (e.g. "testdata" matches "a/testdata/b.go").
		if !strings.Contains(pat, "/") {
			for _, seg := range segments {
				if matched, _ := filepath.Match(pat, seg); matched {
					return true
				}
			}
			if matched, _ := filepath.Match(pat, base); matched {
				return true
			}
		} else {
			if matched, _ := filepath.Match(pat, norm); matched {
				return true
			}
		}
	}
	return false
}
