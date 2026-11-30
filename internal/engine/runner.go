package engine

import (
	"context"
	"fmt"
	"io"

	"github.com/Dharshan2208/git-scanner/internal/aggregator"
	"github.com/Dharshan2208/git-scanner/internal/config"
	"github.com/Dharshan2208/git-scanner/internal/detector"
	"github.com/Dharshan2208/git-scanner/internal/lifecycle"
	"github.com/Dharshan2208/git-scanner/internal/metrics"
	"github.com/Dharshan2208/git-scanner/internal/repo"
	"github.com/Dharshan2208/git-scanner/internal/scanner"
	"github.com/Dharshan2208/git-scanner/internal/types"
	"github.com/Dharshan2208/git-scanner/internal/walker"
	"github.com/Dharshan2208/git-scanner/internal/worker"
)

// Config defines what target to scan and how to execute the scan.
type Config struct {
	Input      string
	ScanConfig config.Config
	Progress   io.Writer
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
	scanCfg := cfg.ScanConfig
	if scanCfg.Extensions == nil {
		scanCfg.Extensions = config.DefaultExtensions()
	}
	if scanCfg.SkipDirs == nil {
		scanCfg.SkipDirs = config.DefaultSkipDirs()
	}
	if scanCfg.SkipFiles == nil {
		scanCfg.SkipFiles = config.DefaultSkipFiles()
	}

	var (
		eng *detector.Engine
		err error
	)
	if scanCfg.SignaturesFile != "" {
		eng, err = detector.NewEngineFromFile(scanCfg.SignaturesFile)
	} else {
		eng, err = detector.NewEngine()
	}
	if err != nil {
		return nil, fmt.Errorf("initialize detector engine: %w", err)
	}

	sc, err := scanner.New(eng, scanCfg.EntropyThreshold)
	if err != nil {
		return nil, fmt.Errorf("initialize scanner: %w", err)
	}

	if m != nil {
		m.StartPhase(metrics.PhaseResolve)
	}
	path, cleanup, err := repo.Resolve(ctx, cfg.Input, repo.ResolveOptions{
		Shallow:  !scanCfg.History,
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

	ignorePatterns, err := config.LoadIgnoreFile(path)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", config.IgnoreFileName, err)
	}

	excludePatterns := make([]string, 0, len(ignorePatterns)+len(scanCfg.ExcludePatterns))
	excludePatterns = append(excludePatterns, ignorePatterns...)
	excludePatterns = append(excludePatterns, scanCfg.ExcludePatterns...)

	filter := walker.Filter{
		Extensions:      scanCfg.Extensions,
		SkipDirs:        scanCfg.SkipDirs,
		SkipFiles:       scanCfg.SkipFiles,
		ExcludePatterns: excludePatterns,
	}

	if scanCfg.History {
		findings, err := lifecycle.RunParallelHistoryScanWithOptions(ctx, path, lifecycle.HistoryOptions{
			Scanner: sc,
			Filter:  filter,
			Workers: scanCfg.Workers,
		}, m)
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
	results := worker.StartWorkerPoolWithScanner(ctx, sc, scanCfg.Workers, jobs, m)

	walkErrCh := make(chan error, 1)
	go func() {
		walkErr := walker.WalkWithFilter(ctx, path, filter, jobs, m)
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
