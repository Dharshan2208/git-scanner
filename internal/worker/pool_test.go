package worker

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Dharshan2208/git-scanner/internal/detector"
	"github.com/Dharshan2208/git-scanner/internal/metrics"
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

func TestStartWorkerPool_NoDeadlockOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	jobs := make(chan Job, 10)
	results := StartWorkerPool(ctx, testEngine, jobs, nil)

	// Send jobs that produce multiple findings so workers try to send on unbuffered results.
	for i := 0; i < 5; i++ {
		jobs <- Job{
			FilePath: "secret.go",
			Content:  `const k = "ghp_1234567890abcdef1234567890abcdef1234"`,
		}
	}
	close(jobs)

	// Cancel immediately without draining results — workers must exit without deadlocking.
	cancel()

	done := make(chan struct{})
	go func() {
		for range results {
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker pool deadlocked after context cancellation")
	}
}

func TestStartWorkerPool_RecordsBytesScannedForFiles(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "sample.go")
	content := "package main\nconst ok = true\n"
	if err := os.WriteFile(filePath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	m := metrics.New()
	jobs := make(chan Job, 1)
	results := StartWorkerPool(context.Background(), testEngine, jobs, m)

	jobs <- Job{FilePath: filePath}
	close(jobs)
	for range results {
	}

	if got, want := m.Get(metrics.BytesScanned), int64(len(content)); got != want {
		t.Fatalf("BytesScanned = %d, want %d", got, want)
	}
	if got := m.Get(metrics.FilesScanned); got != 1 {
		t.Fatalf("FilesScanned = %d, want 1", got)
	}
}
