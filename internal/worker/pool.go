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

// Job describes a single file or in-memory blob to scan.
type Job struct {
	FilePath string
	Content  string
	Commit   string
	Message  string
}

// StartWorkerPool starts NumCPU workers using default scanner settings and returns the results channel.
func StartWorkerPool(ctx context.Context, eng *detector.Engine, jobs <-chan Job, m *metrics.ScanMetrics) <-chan types.Finding {
	sc, err := scanner.New(eng, detector.DefaultEntropyThreshold)
	if err != nil {
		ch := make(chan types.Finding)
		close(ch)
		return ch
	}
	return StartWorkerPoolWithScanner(ctx, sc, runtime.NumCPU(), jobs, m)
}

// StartWorkerPoolWithScanner starts numWorkers workers using sc and returns the results channel.
func StartWorkerPoolWithScanner(ctx context.Context, sc *scanner.Scanner, numWorkers int, jobs <-chan Job, m *metrics.ScanMetrics) <-chan types.Finding {
	results := make(chan types.Finding)
	if sc == nil {
		close(results)
		return results
	}
	if numWorkers <= 0 {
		numWorkers = runtime.NumCPU()
	}

	var wg sync.WaitGroup
	wg.Add(numWorkers)

	for i := 0; i < numWorkers; i++ {
		go worker(ctx, sc, jobs, results, &wg, m)
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	return results
}

func worker(ctx context.Context, sc *scanner.Scanner, jobs <-chan Job, results chan<- types.Finding, wg *sync.WaitGroup, m *metrics.ScanMetrics) {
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
				findings, scanErr = sc.ScanContent(ctx, job.Content, job.FilePath, job.Commit, job.Message)
				if m != nil {
					m.AddBytes(int64(len(job.Content)))
				}
			} else {
				findings, scanErr = sc.ScanFile(ctx, job.FilePath, job.Commit, job.Message)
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
