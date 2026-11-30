package lifecycle

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Dharshan2208/git-scanner/internal/detector"
	"github.com/Dharshan2208/git-scanner/internal/metrics"
	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
)

var testEngine *detector.Engine

func TestMain(m *testing.M) {
	var err error
	testEngine, err = detector.NewEngine()
	if err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func TestRunParallelHistoryScan_TracksRemovalInCleanCommit(t *testing.T) {
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatalf("PlainInit: %v", err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatalf("Worktree: %v", err)
	}

	commitFile := func(name, content, msg string, when time.Time) string {
		t.Helper()
		full := filepath.Join(dir, name)
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatalf("WriteFile %s: %v", name, err)
		}
		if _, err := wt.Add(name); err != nil {
			t.Fatalf("wt.Add %s: %v", name, err)
		}
		hash, err := wt.Commit(msg, &git.CommitOptions{
			Author: &object.Signature{
				Name:  "Test User",
				Email: "test@example.com",
				When:  when,
			},
		})
		if err != nil {
			t.Fatalf("wt.Commit %q: %v", msg, err)
		}
		return hash.String()
	}

	baseTime := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	secretContent := "package main\nconst pat = \"ghp_1234567890abcdef1234567890abcdef1234\"\n"
	readmeContent := "# Demo Repo\n"
	cleanAppContent := "package main\nconst pat = \"\"\n"

	c1 := commitFile("app.go", secretContent, "feat: add secret", baseTime)
	_ = commitFile("README.md", readmeContent, "docs: add readme", baseTime.Add(time.Minute))
	c3 := commitFile("app.go", cleanAppContent, "fix: remove secret", baseTime.Add(2*time.Minute))

	m := metrics.New()
	m.StartScan()
	findings, err := RunParallelHistoryScan(context.Background(), dir, testEngine, m)
	if err != nil {
		t.Fatalf("RunParallelHistoryScan failed: %v", err)
	}
	m.Finish()

	var patFindingFound bool
	for _, f := range findings {
		if f.Type == "GitHub Classic PAT" {
			patFindingFound = true
			if f.StillPresentInHEAD {
				t.Errorf("expected StillPresentInHEAD=false after clean removal commit %s", c3)
			}
			if f.IntroducedCommit != c1 {
				t.Errorf("IntroducedCommit = %s, want %s", f.IntroducedCommit, c1)
			}
			if f.RemovedCommit != c3 {
				t.Errorf("RemovedCommit = %s, want %s", f.RemovedCommit, c3)
			}
			if f.ExposureCommits != 2 {
				t.Errorf("ExposureCommits = %d, want 2", f.ExposureCommits)
			}
		}
	}
	if !patFindingFound {
		t.Fatalf("expected GitHub Classic PAT finding, got %+v", findings)
	}

	// Diff-based streaming scanner only scans app.go in commit 1 and commit 3;
	// commit 2 only changed README.md (filtered out) and did not re-scan app.go.
	wantBytes := int64(len(secretContent) + len(cleanAppContent))
	if gotBytes := m.Get(metrics.BytesScanned); gotBytes != wantBytes {
		t.Errorf("BytesScanned = %d, want %d", gotBytes, wantBytes)
	}
	if gotFiles := m.Get(metrics.FilesScanned); gotFiles != 2 {
		t.Errorf("FilesScanned = %d, want 2 changed scannable blobs", gotFiles)
	}
}
