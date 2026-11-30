package lifecycle

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Dharshan2208/git-scanner/internal/aggregator"
	"github.com/Dharshan2208/git-scanner/internal/detector"
	"github.com/Dharshan2208/git-scanner/internal/git"
	"github.com/Dharshan2208/git-scanner/internal/metrics"
	"github.com/Dharshan2208/git-scanner/internal/scanner"
	"github.com/Dharshan2208/git-scanner/internal/types"
	"github.com/Dharshan2208/git-scanner/internal/utils"
	"github.com/Dharshan2208/git-scanner/internal/walker"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// HistoryOptions configures parallel history scanning and file filtering.
type HistoryOptions struct {
	Scanner *scanner.Scanner
	Filter  walker.Filter
	Workers int
}

// CommitTreeScanner scans commit trees or changed file diffs using streaming readers.
type CommitTreeScanner struct {
	BasePath string
	Engine   *detector.Engine
	Scanner  *scanner.Scanner
	Filter   walker.Filter
	Metrics  *metrics.ScanMetrics // optional; records file/bytes counters
}

func (s *CommitTreeScanner) resolvedScanner() (*scanner.Scanner, error) {
	if s.Scanner != nil {
		return s.Scanner, nil
	}
	return scanner.New(s.Engine, detector.DefaultEntropyThreshold)
}

// ScanChangedFiles streams only filtered changed/inserted git blobs via f.Reader().
func (s *CommitTreeScanner) ScanChangedFiles(ctx context.Context, info git.CommitInfo, files []*object.File) []types.Finding {
	sc, err := s.resolvedScanner()
	if err != nil {
		return nil
	}

	if s.Metrics != nil {
		s.Metrics.Inc(metrics.CommitsScanned)
	}

	var findings []types.Finding
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return findings
		}
		if !walker.ShouldScanGitFile(f, s.Filter) {
			continue
		}

		rc, err := f.Reader()
		if err != nil {
			continue
		}

		fullPath := filepath.Join(s.BasePath, f.Name)
		results, scanErr := sc.ScanReader(ctx, rc, fullPath, info.Hash, info.Message)
		_ = rc.Close()

		if s.Metrics != nil {
			s.Metrics.Inc(metrics.FilesScanned)
			s.Metrics.AddBytes(f.Size)
		}

		if scanErr != nil && ctx.Err() != nil {
			return findings
		}
		findings = append(findings, results...)
	}
	return findings
}

// ScanCommit scans every file in the given commit tree and returns findings.
func (s *CommitTreeScanner) ScanCommit(ctx context.Context, info git.CommitInfo, tree *object.Tree) []types.Finding {
	jobs, err := walker.CollectJobsFromTreeWithFilter(ctx, tree, s.BasePath, s.Filter)
	if err != nil {
		return nil
	}

	sc, err := s.resolvedScanner()
	if err != nil {
		return nil
	}

	if s.Metrics != nil {
		s.Metrics.Inc(metrics.CommitsScanned)
	}

	var findings []types.Finding
	for _, job := range jobs {
		if s.Metrics != nil {
			s.Metrics.Inc(metrics.FilesScanned)
			s.Metrics.AddBytes(int64(len(job.Content)))
		}
		results, scanErr := sc.ScanContent(ctx, job.Content, job.FilePath, info.Hash, info.Message)
		if scanErr != nil && ctx.Err() != nil {
			return findings
		}
		findings = append(findings, results...)
	}
	return findings
}

// RunParallelHistoryScan performs a parallel topological diff history scan using default filter and NumCPU workers.
func RunParallelHistoryScan(ctx context.Context, repoPath string, eng *detector.Engine, m *metrics.ScanMetrics) ([]types.Finding, error) {
	sc, err := scanner.New(eng, detector.DefaultEntropyThreshold)
	if err != nil {
		return nil, err
	}
	return RunParallelHistoryScanWithOptions(ctx, repoPath, HistoryOptions{
		Scanner: sc,
		Filter:  walker.DefaultFilter(),
	}, m)
}

// RunParallelHistoryScanWithOptions performs a parallel topological diff history scan with custom options.
func RunParallelHistoryScanWithOptions(ctx context.Context, repoPath string, opts HistoryOptions, m *metrics.ScanMetrics) ([]types.Finding, error) {
	if opts.Scanner == nil {
		return nil, fmt.Errorf("scanner is nil")
	}

	diffScanner := &CommitTreeScanner{
		BasePath: repoPath,
		Scanner:  opts.Scanner,
		Filter:   opts.Filter,
		Metrics:  m,
	}

	if m != nil {
		m.StartPhase(metrics.PhaseHistory)
	}

	results, err := git.ScanHistoryDiffs(ctx, repoPath, opts.Workers, diffScanner)
	if err != nil {
		return nil, fmt.Errorf("parallel history scan failed: %w", err)
	}

	if m != nil {
		m.EndPhase(metrics.PhaseHistory)
		m.StartPhase(metrics.PhaseLifecycle)
	}

	enriched := buildLifecycleFromDiffs(ctx, results, repoPath, m)
	if m != nil {
		m.EndPhase(metrics.PhaseLifecycle)
	}

	return enriched, nil
}

type secretLifecycle struct {
	IntroducedCommit string
	RemovedCommit    string
	ExposureCommits  int
	Active           bool
}

func secretKey(f types.Finding) string {
	return f.Type + "\x00" + f.Match
}

func formatExposure(exposureCommits int, stillPresent bool, removedCommit string) string {
	if exposureCommits <= 0 {
		return ""
	}

	commitWord := "commits"
	if exposureCommits == 1 {
		commitWord = "commit"
	}

	if stillPresent {
		return fmt.Sprintf("Exposed for %d %s (still present in HEAD)", exposureCommits, commitWord)
	}
	if removedCommit != "" {
		short := utils.ShortHash(removedCommit, 8)
		return fmt.Sprintf("Exposed for %d %s (removed in commit %s)", exposureCommits, commitWord, short)
	}
	return fmt.Sprintf("Exposed for %d %s", exposureCommits, commitWord)
}

func buildLifecycleFromDiffs(ctx context.Context, results []git.CommitScanResult, basePath string, m *metrics.ScanMetrics) []types.Finding {
	sort.Slice(results, func(i, j int) bool {
		return results[i].Info.OrderIndex < results[j].Info.OrderIndex
	})

	lifecycles := make(map[string]*secretLifecycle)
	fileSecrets := make(map[string]map[string]struct{})
	activeCounts := make(map[string]int)
	prevActive := make(map[string]struct{})

	for _, res := range results {
		if err := ctx.Err(); err != nil {
			break
		}

		// Clear prior secret state for any file modified/inserted/deleted in this commit.
		for _, tp := range res.TouchedPaths {
			fullTouched := filepath.Join(basePath, tp)
			for sk := range fileSecrets[fullTouched] {
				activeCounts[sk]--
				if activeCounts[sk] <= 0 {
					delete(activeCounts, sk)
				}
			}
			delete(fileSecrets, fullTouched)
		}

		// Record secrets present in the touched files of this commit.
		for _, f := range res.Findings {
			sk := secretKey(f)
			if fileSecrets[f.File] == nil {
				fileSecrets[f.File] = make(map[string]struct{})
			}
			if _, exists := fileSecrets[f.File][sk]; !exists {
				fileSecrets[f.File][sk] = struct{}{}
				activeCounts[sk]++
			}
		}

		// Secrets previously active across any file that dropped to zero are removed.
		for sk := range prevActive {
			if activeCounts[sk] > 0 {
				continue
			}
			if lc, ok := lifecycles[sk]; ok && lc.Active {
				lc.Active = false
				lc.RemovedCommit = res.Info.Hash
			}
			delete(prevActive, sk)
		}

		// Increment exposure for every secret currently active in this commit snapshot.
		for sk, count := range activeCounts {
			if count <= 0 {
				continue
			}
			lc, ok := lifecycles[sk]
			if !ok {
				lc = &secretLifecycle{IntroducedCommit: res.Info.Hash}
				lifecycles[sk] = lc
			}
			lc.Active = true
			lc.ExposureCommits++
			prevActive[sk] = struct{}{}
		}
	}

	var enriched []types.Finding
	seen := make(map[string]bool)

	for _, res := range results {
		for _, f := range res.Findings {
			key := f.DedupKey()
			if seen[key] {
				continue
			}
			seen[key] = true

			if lc, ok := lifecycles[secretKey(f)]; ok {
				f.IntroducedCommit = lc.IntroducedCommit
				f.ExposureCommits = lc.ExposureCommits
				f.StillPresentInHEAD = lc.Active
				if !lc.Active {
					f.RemovedCommit = lc.RemovedCommit
				}
				f.ExposureWindow = strings.ReplaceAll(
					formatExposure(lc.ExposureCommits, lc.Active, lc.RemovedCommit),
					"\n", " ",
				)
			}

			enriched = append(enriched, f)
		}
	}

	aggregator.SortFindings(enriched)

	if m != nil {
		for _, f := range enriched {
			m.AddFindings(f.Type, 1)
		}
	}

	return enriched
}

// BuildLifecycle processes findings in topological commit order (oldest -> newest)
// when all commit findings are supplied upfront.
func BuildLifecycle(ctx context.Context, findings []types.Finding, repoPath string, m *metrics.ScanMetrics) []types.Finding {
	commitsByHash := make(map[string][]types.Finding)
	for _, f := range findings {
		commitsByHash[f.Commit] = append(commitsByHash[f.Commit], f)
	}

	commitOrder, _ := git.GetCommitOrder(ctx, repoPath)

	var orderedCommits []commitEntry
	if len(commitOrder) > 0 {
		orderedCommits = make([]commitEntry, 0, len(commitOrder))
		for hash, order := range commitOrder {
			orderedCommits = append(orderedCommits, commitEntry{hash: hash, order: order})
		}
	} else {
		orderedCommits = make([]commitEntry, 0, len(commitsByHash))
		for hash := range commitsByHash {
			orderedCommits = append(orderedCommits, commitEntry{hash: hash, order: 0})
		}
	}
	sortCommitsByOrder(orderedCommits)

	lifecycles := make(map[string]*secretLifecycle)
	activeKeys := make(map[string]struct{})

	for _, co := range orderedCommits {
		if err := ctx.Err(); err != nil {
			break
		}

		commitFindings := commitsByHash[co.hash]
		presentKeys := make(map[string]struct{})
		for _, f := range commitFindings {
			presentKeys[secretKey(f)] = struct{}{}
		}

		for key := range activeKeys {
			if _, ok := presentKeys[key]; ok {
				continue
			}
			if lc, ok := lifecycles[key]; ok && lc.Active {
				lc.Active = false
				lc.RemovedCommit = co.hash
			}
			delete(activeKeys, key)
		}

		for key := range presentKeys {
			lc, ok := lifecycles[key]
			if !ok {
				lc = &secretLifecycle{IntroducedCommit: co.hash}
				lifecycles[key] = lc
			}
			lc.Active = true
			lc.ExposureCommits++
			activeKeys[key] = struct{}{}
		}
	}

	var enriched []types.Finding
	seen := make(map[string]bool)

	for _, f := range findings {
		key := f.DedupKey()
		if seen[key] {
			continue
		}
		seen[key] = true

		if lc, ok := lifecycles[secretKey(f)]; ok {
			f.IntroducedCommit = lc.IntroducedCommit
			f.ExposureCommits = lc.ExposureCommits
			f.StillPresentInHEAD = lc.Active
			if !lc.Active {
				f.RemovedCommit = lc.RemovedCommit
			}
			f.ExposureWindow = strings.ReplaceAll(
				formatExposure(lc.ExposureCommits, lc.Active, lc.RemovedCommit),
				"\n", " ",
			)
		}

		enriched = append(enriched, f)
	}

	aggregator.SortFindings(enriched)

	if m != nil {
		for _, f := range enriched {
			m.AddFindings(f.Type, 1)
		}
	}

	return enriched
}

type commitEntry struct {
	hash  string
	order int
}

func sortCommitsByOrder(commits []commitEntry) {
	sort.Slice(commits, func(i, j int) bool {
		return commits[i].order < commits[j].order
	})
}
