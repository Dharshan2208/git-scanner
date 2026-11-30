package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Dharshan2208/git-scanner/internal/metrics"
	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
)

func TestRun_WorkingTreeAndHistory(t *testing.T) {
	dir := t.TempDir()
	r, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatalf("PlainInit: %v", err)
	}
	wt, err := r.Worktree()
	if err != nil {
		t.Fatalf("Worktree: %v", err)
	}

	secretFile := filepath.Join(dir, "config.go")
	if err := os.WriteFile(secretFile, []byte("package cfg\nconst k = \"ghp_1234567890abcdef1234567890abcdef1234\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := wt.Add("config.go"); err != nil {
		t.Fatal(err)
	}
	if _, err := wt.Commit("add key", &git.CommitOptions{
		Author: &object.Signature{Name: "Tester", Email: "t@example.com", When: time.Now()},
	}); err != nil {
		t.Fatal(err)
	}

	t.Run("working tree scan", func(t *testing.T) {
		m := metrics.New()
		res, err := Run(context.Background(), Config{Input: dir}, m)
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if res.WalkErr != nil {
			t.Fatalf("unexpected WalkErr: %v", res.WalkErr)
		}
		if len(res.Findings) == 0 {
			t.Fatal("expected findings in working tree scan")
		}
		if m.Get(metrics.BytesScanned) == 0 {
			t.Error("expected BytesScanned > 0")
		}
	})

	t.Run("history scan", func(t *testing.T) {
		m := metrics.New()
		res, err := Run(context.Background(), Config{Input: dir, History: true}, m)
		if err != nil {
			t.Fatalf("Run history failed: %v", err)
		}
		if len(res.Findings) == 0 {
			t.Fatal("expected findings in history scan")
		}
		if !res.Findings[0].StillPresentInHEAD {
			t.Error("expected StillPresentInHEAD=true")
		}
	})

	t.Run("missing target returns error", func(t *testing.T) {
		_, err := Run(context.Background(), Config{Input: filepath.Join(dir, "missing")}, nil)
		if err == nil {
			t.Fatal("expected error for missing path")
		}
	})
}
