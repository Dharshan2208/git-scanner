package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfig_ValidateAndHelpers(t *testing.T) {
	t.Run("default config validates with local path", func(t *testing.T) {
		cfg := Default()
		cfg.LocalPath = "."
		target, err := cfg.Validate()
		if err != nil {
			t.Fatalf("Validate failed: %v", err)
		}
		if target != "." {
			t.Errorf("target = %q, want .", target)
		}
		if !cfg.Extensions[".tf"] || !cfg.Extensions[".sh"] || !cfg.Extensions[".toml"] {
			t.Errorf("expected .tf, .sh, .toml in default extensions")
		}
	})

	t.Run("rejects invalid workers and entropy threshold", func(t *testing.T) {
		cfg := Default()
		cfg.LocalPath = "."
		cfg.Workers = -1
		if _, err := cfg.Validate(); err == nil {
			t.Fatal("expected error for negative workers")
		}

		cfg = Default()
		cfg.LocalPath = "."
		cfg.EntropyThreshold = 9.0
		if _, err := cfg.Validate(); err == nil {
			t.Fatal("expected error for entropy threshold > 8")
		}
	})

	t.Run("ParseExtensions normalizes dots and whitespace", func(t *testing.T) {
		exts := ParseExtensions([]string{"go, .PY", "tf"})
		for _, want := range []string{".go", ".py", ".tf"} {
			if !exts[want] {
				t.Errorf("expected %q in parsed extensions %v", want, exts)
			}
		}
	})

	t.Run("LoadIgnoreFile and ShouldExclude", func(t *testing.T) {
		dir := t.TempDir()
		patterns, err := LoadIgnoreFile(dir)
		if err != nil || len(patterns) != 0 {
			t.Fatalf("missing ignore file should return nil, nil; got (%v, %v)", patterns, err)
		}

		ignoreContent := "# comment\n\nfixtures/\n*.min.js\ntest/data/*.json\n"
		if err := os.WriteFile(filepath.Join(dir, IgnoreFileName), []byte(ignoreContent), 0o600); err != nil {
			t.Fatal(err)
		}
		patterns, err = LoadIgnoreFile(dir)
		if err != nil {
			t.Fatalf("LoadIgnoreFile: %v", err)
		}

		cases := []struct {
			path string
			want bool
		}{
			{"fixtures/secret.env", true},
			{"bundle.min.js", true},
			{"src/bundle.min.js", true},
			{"test/data/mock.json", true},
			{"src/main.go", false},
		}
		for _, tc := range cases {
			if got := ShouldExclude(tc.path, patterns); got != tc.want {
				t.Errorf("ShouldExclude(%q) = %v, want %v", tc.path, got, tc.want)
			}
		}
	})
}
