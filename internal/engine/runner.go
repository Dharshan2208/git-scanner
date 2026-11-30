package engine

import (
	"context"
	"fmt"
	"io"

	"github.com/Dharshan2208/git-scanner/internal/aggregator"
	"github.com/Dharshan2208/git-scanner/internal/detector"
	"github.com/Dharshan2208/git-scanner/internal/lifecycle"
	"github.com/Dharshan2208/git-scanner/internal/metrics"
	"github.com/Dharshan2208/git-scanner/internal/repo"
	"github.com/Dharshan2208/git-scanner/internal/types"
	"github.com/Dharshan2208/git-scanner/internal/walker"
	"github.com/Dharshan2208/git-scanner/internal/worker"
)

// Config defines what target to scan and how to execute the scan.
type Config struct {
	Input    string
	History  bool
	Progress io.Writer
}

// Result contains the resolved scan target path, findings, and any non-fatal walk error.
type Result struct {
	TargetPath string
	Findings   []types.Finding
	WalkErr    error
}

// Run resolves the target repository, runs either history or working-tree scanning,
// and cleans up any temporary remote clone before returning.
func Run(ctx context.Context, cfg Config, m *metrics.ScanMetrics) (*Result, error) {
	eng, err := detector.NewEngine()
	if err != nil {
		return nil, fmt.Errorf("initialize detector engine: %w", err)
	}

	if m != nil {
		m.StartPhase(metrics.PhaseResolve)
	}
	path, cleanup, err := repo.Resolve(ctx, cfg.Input, repo.ResolveOptions{
		Shallow:  !cfg.History,
		Progress: cfg.Progress,
	})
	if err != nil {
		return nil, fmt.Errorf("resolve failed: %w", err)
	}
	defer func() {
		_ = cleanup()
	}()
	if m != nil {
		m.EndPhase(metrics.PhaseResolve)
	}

	if cfg.History {
		findings, err := lifecycle.RunParallelHistoryScan(ctx, path, eng, m)
		if err != nil {
			return nil, fmt.Errorf("history scan failed: %w", err)
		}
		return &Result{
			TargetPath: path,
			Findings:   findings,
		}, nil
	}

	if m != nil {
		m.StartPhase(metrics.PhaseWalk)
		m.StartPhase(metrics.PhaseScan)
	}

	jobs := make(chan worker.Job, 200)
	results := worker.StartWorkerPool(ctx, eng, jobs, m)

	walkErrCh := make(chan error, 1)
	go func() {
		walkErr := walker.Walk(ctx, path, jobs, m)
		if m != nil {
			m.EndPhase(metrics.PhaseWalk)
		}
		walkErrCh <- walkErr
	}()

	if m != nil {
		m.StartPhase(metrics.PhaseAggregate)
	}
	aggregatedFindings := aggregator.Aggregate(ctx, results, m)
	if m != nil {
		m.EndPhase(metrics.PhaseAggregate)
		m.EndPhase(metrics.PhaseScan)
	}

	walkErr := <-walkErrCh

	return &Result{
		TargetPath: path,
		Findings:   aggregatedFindings,
		WalkErr:    walkErr,
	}, nil
}
