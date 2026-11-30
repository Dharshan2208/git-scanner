package output

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Dharshan2208/git-scanner/internal/types"
)

func TestSaveReport_ErrorsAndPermissions(t *testing.T) {
	findings := []types.Finding{
		{File: "app.go", Line: 10, Type: "GitHub Classic PAT", Match: "ghp_1234567890abcdef1234567890abcdef1234"},
	}

	t.Run("unknown format returns error", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "report.xml")
		if err := SaveReport(findings, ".", out, "xml", nil); err == nil {
			t.Fatal("expected error for unsupported format, got nil")
		}
	})

	t.Run("unwritable path returns error", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "missing-dir", "report.md")
		if err := SaveReport(findings, ".", out, "markdown", nil); err == nil {
			t.Fatal("expected error for unwritable path, got nil")
		}
	})

	t.Run("markdown and json write with 0600 permissions", func(t *testing.T) {
		dir := t.TempDir()
		mdPath := filepath.Join(dir, "report.md")
		jsonPath := filepath.Join(dir, "report.json")

		if err := SaveReport(findings, dir, mdPath, "markdown", nil); err != nil {
			t.Fatalf("SaveReport markdown failed: %v", err)
		}
		if err := SaveReport(findings, dir, jsonPath, "json", nil); err != nil {
			t.Fatalf("SaveReport json failed: %v", err)
		}

		for _, p := range []string{mdPath, jsonPath} {
			info, err := os.Stat(p)
			if err != nil {
				t.Fatalf("stat %s: %v", p, err)
			}
			if got := info.Mode().Perm(); got != 0o600 {
				t.Errorf("%s permissions = %o, want 0600", p, got)
			}
		}
	})
}
