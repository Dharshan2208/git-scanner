package cmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Dharshan2208/git-scanner/internal/config"
)

func TestRunScan_ValidationAndFlags(t *testing.T) {
	newOpts := func() *scanOptions {
		return &scanOptions{cfg: config.Default()}
	}

	t.Run("rejects mutually exclusive flags", func(t *testing.T) {
		opts := newOpts()
		opts.cfg.LocalPath = "."
		opts.cfg.RepoURL = "https://github.com/example/repo.git"
		if err := runScan(context.Background(), opts); err == nil {
			t.Fatal("expected error when both --local and --repo are set")
		}
	})

	t.Run("rejects missing target flags", func(t *testing.T) {
		opts := newOpts()
		if err := runScan(context.Background(), opts); err == nil {
			t.Fatal("expected error when neither --local nor --repo is set")
		}
	})

	t.Run("rejects unsupported format before scanning", func(t *testing.T) {
		opts := newOpts()
		opts.cfg.LocalPath = filepath.Join(t.TempDir(), "does-not-matter")
		opts.cfg.Format = "xml"
		if err := runScan(context.Background(), opts); err == nil {
			t.Fatal("expected error for invalid format, got nil")
		}
	})

	t.Run("returns error when output path cannot be written", func(t *testing.T) {
		dir := t.TempDir()
		opts := newOpts()
		opts.cfg.LocalPath = dir
		opts.cfg.OutputFile = filepath.Join(dir, "missing-subdir", "report.md")
		if err := runScan(context.Background(), opts); err == nil {
			t.Fatal("expected error when writing report fails, got nil")
		}
	})

	t.Run("fail-on-findings returns FindingsError after scan", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "leak.go"), []byte(`package main; const k = "ghp_1234567890abcdef1234567890abcdef1234"`), 0o600); err != nil {
			t.Fatal(err)
		}
		opts := newOpts()
		opts.cfg.LocalPath = dir
		opts.cfg.FailOnFindings = true

		err := runScan(context.Background(), opts)
		var fe FindingsError
		if !errors.As(err, &fe) || fe.Count == 0 {
			t.Fatalf("expected FindingsError with Count > 0, got %v", err)
		}
	})
}
