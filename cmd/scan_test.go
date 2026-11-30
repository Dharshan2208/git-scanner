package cmd

import (
	"context"
	"path/filepath"
	"testing"
)

func TestRunScan_ValidationAndOutputErrors(t *testing.T) {
	t.Run("rejects mutually exclusive flags", func(t *testing.T) {
		opts := &scanOptions{
			localPath: ".",
			repoURL:   "https://github.com/example/repo.git",
			format:    "markdown",
		}
		if err := runScan(context.Background(), opts); err == nil {
			t.Fatal("expected error when both --local and --repo are set")
		}
	})

	t.Run("rejects missing target flags", func(t *testing.T) {
		opts := &scanOptions{format: "markdown"}
		if err := runScan(context.Background(), opts); err == nil {
			t.Fatal("expected error when neither --local nor --repo is set")
		}
	})

	t.Run("rejects unsupported format before scanning", func(t *testing.T) {
		opts := &scanOptions{
			localPath: filepath.Join(t.TempDir(), "does-not-matter"),
			format:    "xml",
		}
		if err := runScan(context.Background(), opts); err == nil {
			t.Fatal("expected error for invalid format, got nil")
		}
	})

	t.Run("returns error when output path cannot be written", func(t *testing.T) {
		dir := t.TempDir()
		opts := &scanOptions{
			localPath:  dir,
			outputFile: filepath.Join(dir, "missing-subdir", "report.md"),
			format:     "markdown",
		}
		if err := runScan(context.Background(), opts); err == nil {
			t.Fatal("expected error when writing report fails, got nil")
		}
	})
}
