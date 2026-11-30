package worker

import (
	"context"
	"os"
	"runtime"
	"sync"

	"github.com/Dharshan2208/git-scanner/internal/detector"
	"github.com/Dharshan2208/git-scanner/internal/metrics"
	"github.com/Dharshan2208/git-scanner/internal/scanner"
	"github.com/Dharshan2208/git-scanner/internal/types"
)

type Finding = types.Finding

type Job struct {
	FilePath string
	Content  string
	Commit   string
	Message  string
}

// StartWorkerPool starts workers and returns results channel.
// If m is non-nil it records per-file scan metrics.
func StartWorkerPool(ctx context.Context, eng *detector.Engine, jobs <-chan Job, m *metrics.ScanMetrics) <-chan Finding {
	results := make(chan Finding)
	var wg sync.WaitGroup

	numWorkers := runtime.NumCPU()
	wg.Add(numWorkers)

	for i := 0; i < numWorkers; i++ {
		go worker(ctx, eng, jobs, results, &wg, m)
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	return results
}

// worker processes files until the context is cancelled or the jobs channel is closed.
func worker(ctx context.Context, eng *detector.Engine, jobs <-chan Job, results chan<- Finding, wg *sync.WaitGroup, m *metrics.ScanMetrics) {
	defer wg.Done()

	for {
		select {
		case <-ctx.Done():
			for range jobs {
			}
			return
		case job, ok := <-jobs:
			if !ok {
				return
			}

			if m != nil {
				m.Inc(metrics.FilesScanned)
			}

			var (
				findings []types.Finding
				scanErr  error
			)
			if job.Content != "" {
				findings, scanErr = scanner.ScanContent(ctx, eng, job.Content, job.FilePath, job.Commit, job.Message)
				if m != nil {
					m.AddBytes(int64(len(job.Content)))
				}
			} else {
				findings, scanErr = scanner.ScanFile(ctx, eng, job.FilePath, job.Commit, job.Message)
				if scanErr == nil && m != nil {
					if info, statErr := os.Stat(job.FilePath); statErr == nil {
						m.AddBytes(info.Size())
					}
				}
			}

			for _, f := range findings {
				if job.Commit != "" {
					f.Commit = job.Commit
					f.Message = job.Message
				}
				select {
				case results <- f:
				case <-ctx.Done():
					return
				}
			}
		}
	}
}
