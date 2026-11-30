package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/Dharshan2208/git-scanner/internal/aggregator"
	"github.com/Dharshan2208/git-scanner/internal/git"
	"github.com/Dharshan2208/git-scanner/internal/metrics"
	"github.com/Dharshan2208/git-scanner/internal/scanner"
	"github.com/Dharshan2208/git-scanner/internal/types"
	"github.com/Dharshan2208/git-scanner/internal/utils"
	"github.com/Dharshan2208/git-scanner/internal/walker"
	"github.com/go-git/go-git/v5/plumbing/object"
)

type CommitTreeScanner struct {
	BasePath string
	Metrics  *metrics.ScanMetrics // optional; records file/bytes counters
}

// ScanCommit scans every file in the given commit tree and returns findings.
func (s *CommitTreeScanner) ScanCommit(ctx context.Context, info git.CommitInfo, tree *object.Tree) []types.Finding {
	jobs, err := walker.CollectJobsFromTree(ctx, tree, s.BasePath)
	if err != nil {
		log.Printf("Warning: failed to collect jobs for commit %s: %v",
			utils.ShortHash(info.Hash, 8), err)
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
		results, scanErr := scanner.ScanContent(ctx, job.Content, job.FilePath, info.Hash, info.Message)
		if scanErr != nil && !errors.Is(scanErr, context.Canceled) && !errors.Is(scanErr, context.DeadlineExceeded) {
			log.Printf("Warning: failed to scan %s@%s: %v",
				job.FilePath, utils.ShortHash(info.Hash, 8), scanErr)
		}
		findings = append(findings, results...)
	}
	return findings
}

// RunParallelHistoryScan performs a full parallel git history scan on the
// repository at repoPath, then enriches findings with lifecycle tracking.
// Returns the enriched findings or an error.
// If m is non-nil it records phase timings and scan counters.
func RunParallelHistoryScan(ctx context.Context, repoPath string, m *metrics.ScanMetrics) ([]types.Finding, error) {
	fmt.Println("Starting PARALLEL git history scan...")
	fmt.Println("(Scanning multiple commits concurrently for faster results)")
	fmt.Println()

	treeScanner := &CommitTreeScanner{
		BasePath: repoPath,
		Metrics:  m,
	}

	// Track history scan phase
	if m != nil {
		m.StartPhase(metrics.PhaseHistory)
	}

	findings, err := git.ScanHistoryParallel(ctx, repoPath, treeScanner)
	if err != nil {
		return nil, fmt.Errorf("parallel history scan failed: %w", err)
	}

	if m != nil {
		m.EndPhase(metrics.PhaseHistory)
	}

	fmt.Println("\nBuilding lifecycle tracking...")
	fmt.Printf("  %d findings across history\n", len(findings))

	if m != nil {
		m.StartPhase(metrics.PhaseLifecycle)
	}
	enriched := BuildLifecycle(ctx, findings, repoPath, m)
	if m != nil {
		m.EndPhase(metrics.PhaseLifecycle)
	}

	return enriched, nil
}

// BuildLifecycle processes findings in commit order (oldest → newest) to
// determine each secret's lifecycle: when it was introduced, removed, how
// many commits it was exposed in, and whether it still exists in HEAD.
//
// It returns a new slice of findings enriched with lifecycle metadata.
// If m is non-nil it records findings-by-type breakdown.
func BuildLifecycle(ctx context.Context, findings []types.Finding, repoPath string, m *metrics.ScanMetrics) []types.Finding {
	type lifecycle struct {
		IntroducedCommit string
		RemovedCommit    string
		ExposureCommits  int
		Active           bool
	}

	secretKey := func(f types.Finding) string {
		return f.Type + "\x00" + f.Match
	}

	formatExposure := func(exposureCommits int, stillPresent bool, removedCommit string) string {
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

	// Group findings by commit
	commitsByHash := make(map[string][]types.Finding)
	for _, f := range findings {
		commitsByHash[f.Commit] = append(commitsByHash[f.Commit], f)
	}

	// Get commit order (oldest → newest)
	commitOrder, err := git.GetCommitOrder(ctx, repoPath)
	if err != nil {
		log.Printf("Warning: could not get commit order, using hash order: %v", err)
	}

	// Sort all repository commit hashes by order index (oldest -> newest)
	// so commits with zero findings still mark prior secrets as removed.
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

	// Process commits oldest → newest to build lifecycle state machine
	lifecycles := make(map[string]*lifecycle)
	activeKeys := make(map[string]struct{})

	for _, co := range orderedCommits {
		// Check for cancellation during lifecycle processing.
		if err := ctx.Err(); err != nil {
			break
		}

		commitFindings := commitsByHash[co.hash]

		presentKeys := make(map[string]struct{})
		for _, f := range commitFindings {
			presentKeys[secretKey(f)] = struct{}{}
		}

		// Mark removals: secrets that existed in previous commit but not in this one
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

		// Mark introductions and count exposures
		for key := range presentKeys {
			lc, ok := lifecycles[key]
			if !ok {
				lc = &lifecycle{IntroducedCommit: co.hash}
				lifecycles[key] = lc
			}
			lc.Active = true
			lc.ExposureCommits++
			activeKeys[key] = struct{}{}
		}
	}

	// Enrich findings with lifecycle info (deduplicated)
	var enriched []types.Finding
	seen := make(map[string]bool)

	for _, f := range findings {
		key := f.File + "|" + fmt.Sprintf("%d", f.Line) + "|" + f.Type + "|" + f.Match
		if seen[key] {
			continue
		}
		seen[key] = true

		lck := secretKey(f)
		if lc, ok := lifecycles[lck]; ok {
			f.IntroducedCommit = lc.IntroducedCommit
			f.ExposureCommits = lc.ExposureCommits
			f.StillPresentInHEAD = lc.Active
			if !lc.Active {
				f.RemovedCommit = lc.RemovedCommit
			}
			f.ExposureWindow = formatExposure(lc.ExposureCommits, lc.Active, lc.RemovedCommit)
			f.ExposureWindow = strings.ReplaceAll(f.ExposureWindow, "\n", " ")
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

// commitEntry pairs a commit hash with its order index for sorting.
type commitEntry struct {
	hash  string
	order int
}

func sortCommitsByOrder(commits []commitEntry) {
	sort.Slice(commits, func(i, j int) bool {
		return commits[i].order < commits[j].order
	})
}
