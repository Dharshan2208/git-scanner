package repo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResolve(t *testing.T) {
	t.Run("existing local directory succeeds with noop cleanup", func(t *testing.T) {
		dir := t.TempDir()
		got, cleanup, err := Resolve(context.Background(), dir, ResolveOptions{Shallow: true})
		if err != nil {
			t.Fatalf("Resolve failed: %v", err)
		}
		if got != dir {
			t.Errorf("got path %q, want %q", got, dir)
		}
		if err := cleanup(); err != nil {
			t.Errorf("cleanup failed: %v", err)
		}
	})

	t.Run("missing local path returns stat error", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "does-not-exist")
		_, _, err := Resolve(context.Background(), missing, ResolveOptions{})
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected ErrNotExist, got %v", err)
		}
	})

	t.Run("cancelled context aborts remote resolve before cloning", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, _, err := Resolve(ctx, "https://github.com/example/nonexistent.git", ResolveOptions{Shallow: true})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	})
}
