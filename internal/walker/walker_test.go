package walker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Dharshan2208/git-scanner/internal/metrics"
	"github.com/Dharshan2208/git-scanner/internal/worker"
	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
)

func TestWalk_CancelDoesNotPanic(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 20; i++ {
		p := filepath.Join(dir, fmt.Sprintf("file_%d.go", i))
		if err := os.WriteFile(p, []byte("package main\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for attempt := 0; attempt < 25; attempt++ {
		ctx, cancel := context.WithCancel(context.Background())
		jobs := make(chan worker.Job) // unbuffered to force blocking on send

		go func() {
			<-jobs
			cancel()
		}()

		err := Walk(ctx, dir, jobs, nil)
		cancel()

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("attempt %d: expected context.Canceled, got %v", attempt, err)
		}
	}
}

func TestWalk_FiltersDirsFilesAndExtensions(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"main.go":                      "package main\n",
		".env":                         "KEY=val\n",
		"image.png":                    "binary",
		"go.sum":                       "checksum",
		"node_modules/lib/a.js":        "console.log(1)",
		"nested/sub/config.yaml":       "a: 1\n",
		"nested/sub/package-lock.json": "{}",
	}
	for rel, content := range files {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	m := metrics.New()
	jobs := make(chan worker.Job, 20)
	errCh := make(chan error, 1)
	go func() {
		errCh <- Walk(context.Background(), dir, jobs, m)
	}()

	var discovered []string
	for j := range jobs {
		rel, err := filepath.Rel(dir, j.FilePath)
		if err != nil {
			t.Fatal(err)
		}
		discovered = append(discovered, rel)
	}
	if err := <-errCh; err != nil {
		t.Fatalf("Walk failed: %v", err)
	}

	if len(discovered) != 3 {
		t.Fatalf("discovered %v (len %d), want 3 files (main.go, .env, nested/sub/config.yaml)", discovered, len(discovered))
	}
	if got := m.Get(metrics.FilesDiscovered); got != 3 {
		t.Errorf("FilesDiscovered = %d, want 3", got)
	}
	if got := m.Get(metrics.FilesSkipped); got != 3 {
		t.Errorf("FilesSkipped = %d, want 3 (image.png, go.sum, package-lock.json)", got)
	}
}

func TestCollectJobsFromTree_SkipsLargeAndIgnoredFiles(t *testing.T) {
	dir := t.TempDir()
	r, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	wt, err := r.Worktree()
	if err != nil {
		t.Fatal(err)
	}

	entries := map[string]string{
		"app.go":            "package app\n",
		"vendor/dep/dep.go": "package dep\n",
		"go.sum":            "mod h1:abc\n",
		"huge.txt":          strings.Repeat("x", 501*1024),
	}
	for rel, content := range entries {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := wt.Add(rel); err != nil {
			t.Fatal(err)
		}
	}
	hash, err := wt.Commit("seed", &git.CommitOptions{
		Author: &object.Signature{Name: "Tester", Email: "t@example.com", When: time.Now()},
	})
	if err != nil {
		t.Fatal(err)
	}
	commit, err := r.CommitObject(hash)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := commit.Tree()
	if err != nil {
		t.Fatal(err)
	}

	jobs, err := CollectJobsFromTree(context.Background(), tree, dir)
	if err != nil {
		t.Fatalf("CollectJobsFromTree: %v", err)
	}
	if len(jobs) != 1 || filepath.Base(jobs[0].FilePath) != "app.go" {
		t.Fatalf("got jobs %+v, want only app.go", jobs)
	}
}
