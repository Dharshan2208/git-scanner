package cmd

import (
	"context"
	"path/filepath"
	"testing"
)

func TestRunScan_ValidationAndOutputErrors(t *testing.T) {
	resetFlags := func() {
		localPath = ""
		repoURL = ""
		outputFile = ""
		format = "markdown"
		history = false
	}

	t.Run("rejects unsupported format before scanning", func(t *testing.T) {
		resetFlags()
		defer resetFlags()

		localPath = filepath.Join(t.TempDir(), "does-not-matter")
		format = "xml"

		if err := runScan(context.Background()); err == nil {
			t.Fatal("expected error for invalid format, got nil")
		}
	})

	t.Run("returns error when output path cannot be written", func(t *testing.T) {
		resetFlags()
		defer resetFlags()

		dir := t.TempDir()
		localPath = dir
		outputFile = filepath.Join(dir, "missing-subdir", "report.md")
		format = "markdown"

		if err := runScan(context.Background()); err == nil {
			t.Fatal("expected error when writing report fails, got nil")
		}
	})
}
