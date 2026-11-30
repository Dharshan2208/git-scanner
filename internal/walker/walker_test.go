package walker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Dharshan2208/git-scanner/internal/worker"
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
