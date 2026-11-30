package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Dharshan2208/git-scanner/internal/types"
	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

type fakeCommitScanner struct{}

func (f *fakeCommitScanner) ScanCommit(_ context.Context, _ CommitInfo, tree *object.Tree) []types.Finding {
	var out []types.Finding
	_ = tree.Files().ForEach(func(file *object.File) error {
		out = append(out, types.Finding{
			File: file.Name,
			Line: 1,
			Type: "TestRule",
		})
		return nil
	})
	return out
}

type fakeDiffScanner struct{}

func (f *fakeDiffScanner) ScanChangedFiles(_ context.Context, _ CommitInfo, files []*object.File) []types.Finding {
	var out []types.Finding
	for _, file := range files {
		out = append(out, types.Finding{
			File: file.Name,
			Line: 1,
			Type: "DiffRule",
		})
	}
	return out
}

func initTestRepo(t *testing.T) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	r, err := gogit.PlainInit(dir, false)
	if err != nil {
		t.Fatalf("PlainInit: %v", err)
	}
	wt, err := r.Worktree()
	if err != nil {
		t.Fatalf("Worktree: %v", err)
	}

	var hashes []string
	base := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
	for i, msg := range []string{"first", "second", "third"} {
		name := "file.txt"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(msg), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := wt.Add(name); err != nil {
			t.Fatal(err)
		}
		h, err := wt.Commit(msg, &gogit.CommitOptions{
			Author: &object.Signature{
				Name:  "Tester",
				Email: "tester@example.com",
				When:  base.Add(time.Duration(i) * time.Minute),
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, h.String())
	}
	return dir, hashes
}

func TestGetCommitOrder_AndScanHistoryParallel(t *testing.T) {
	dir, hashes := initTestRepo(t)

	order, err := GetCommitOrder(context.Background(), dir)
	if err != nil {
		t.Fatalf("GetCommitOrder: %v", err)
	}
	if len(order) != 3 {
		t.Fatalf("got %d commits, want 3", len(order))
	}
	for i, h := range hashes {
		if got := order[h]; got != i {
			t.Errorf("commit %d (%s) order = %d, want %d", i, h, got, i)
		}
	}

	findings, err := ScanHistoryParallel(context.Background(), dir, &fakeCommitScanner{})
	if err != nil {
		t.Fatalf("ScanHistoryParallel: %v", err)
	}
	if len(findings) != 3 {
		t.Fatalf("got %d findings, want 3", len(findings))
	}
	for _, f := range findings {
		if f.Commit == "" || f.Message == "" {
			t.Errorf("expected Commit and Message to be stamped on finding: %+v", f)
		}
	}

	diffResults, err := ScanHistoryDiffs(context.Background(), dir, 2, &fakeDiffScanner{})
	if err != nil {
		t.Fatalf("ScanHistoryDiffs: %v", err)
	}
	if len(diffResults) != 3 {
		t.Fatalf("got %d diff results, want 3", len(diffResults))
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ScanHistoryParallel(ctx, dir, &fakeCommitScanner{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestTopologicalSortCommits_ParentsAlwaysPrecedeChildren(t *testing.T) {
	// Construct a diamond DAG where child timestamps are intentionally earlier than parent
	// to verify topological parent-before-child ordering beats raw timestamps.
	t1 := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	t0 := t1.Add(-time.Hour) // child has earlier timestamp than parent

	hRoot := plumbing.NewHash("1111111111111111111111111111111111111111")
	hChild := plumbing.NewHash("2222222222222222222222222222222222222222")

	root := &object.Commit{
		Hash:      hRoot,
		Committer: object.Signature{When: t1},
	}
	child := &object.Commit{
		Hash:         hChild,
		ParentHashes: []plumbing.Hash{hRoot},
		Committer:    object.Signature{When: t0},
	}

	ordered := topologicalSortCommits([]*object.Commit{child, root})
	if len(ordered) != 2 || ordered[0].Hash != hRoot || ordered[1].Hash != hChild {
		t.Fatalf("expected [root, child], got [%s, %s]", ordered[0].Hash, ordered[1].Hash)
	}
}
