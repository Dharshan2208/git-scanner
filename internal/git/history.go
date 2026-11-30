package git

import (
	"context"
	"fmt"
	"runtime"
	"sort"
	"sync"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/utils/merkletrie"

	"github.com/Dharshan2208/git-scanner/internal/types"
)

// CommitInfo contains metadata about a commit.
type CommitInfo struct {
	Hash       string
	Message    string
	OrderIndex int // Position in topological history (0 = oldest)
}

// CommitScanner is implemented by types that scan a full commit tree.
type CommitScanner interface {
	ScanCommit(ctx context.Context, info CommitInfo, tree *object.Tree) []types.Finding
}

// DiffScanner is implemented by types that scan only changed/inserted files in a commit.
type DiffScanner interface {
	ScanChangedFiles(ctx context.Context, info CommitInfo, files []*object.File) []types.Finding
}

// CommitScanResult holds findings and touched paths from scanning one commit's diff.
type CommitScanResult struct {
	Info         CommitInfo
	Findings     []types.Finding
	TouchedPaths []string
}

func collectCommits(ctx context.Context, repoPath string) ([]*object.Commit, error) {
	r, err := git.PlainOpen(repoPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open repository: %w", err)
	}

	iter, err := r.Log(&git.LogOptions{All: true})
	if err != nil {
		return nil, fmt.Errorf("failed to get commit log: %w", err)
	}

	seen := make(map[plumbing.Hash]struct{})
	var commits []*object.Commit
	if err := iter.ForEach(func(c *object.Commit) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, ok := seen[c.Hash]; ok {
			return nil
		}
		seen[c.Hash] = struct{}{}
		commits = append(commits, c)
		return nil
	}); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}

	return topologicalSortCommits(commits), nil
}

// topologicalSortCommits orders commits so every parent precedes its children (oldest -> newest).
// Ties among ready commits are broken by Committer.When ascending, then commit hash.
func topologicalSortCommits(commits []*object.Commit) []*object.Commit {
	if len(commits) <= 1 {
		return commits
	}

	byHash := make(map[plumbing.Hash]*object.Commit, len(commits))
	inDegree := make(map[plumbing.Hash]int, len(commits))
	children := make(map[plumbing.Hash][]plumbing.Hash, len(commits))

	for _, c := range commits {
		byHash[c.Hash] = c
		inDegree[c.Hash] = 0
	}

	for _, c := range commits {
		for _, parentHash := range c.ParentHashes {
			if _, ok := byHash[parentHash]; ok {
				inDegree[c.Hash]++
				children[parentHash] = append(children[parentHash], c.Hash)
			}
		}
	}

	ready := make([]*object.Commit, 0, len(commits))
	for _, c := range commits {
		if inDegree[c.Hash] == 0 {
			ready = append(ready, c)
		}
	}

	sortReady := func(s []*object.Commit) {
		sort.Slice(s, func(i, j int) bool {
			ti, tj := s[i].Committer.When, s[j].Committer.When
			if !ti.Equal(tj) {
				return ti.Before(tj)
			}
			return s[i].Hash.String() < s[j].Hash.String()
		})
	}
	sortReady(ready)

	ordered := make([]*object.Commit, 0, len(commits))
	for len(ready) > 0 {
		curr := ready[0]
		ready = ready[1:]
		ordered = append(ordered, curr)

		added := false
		for _, childHash := range children[curr.Hash] {
			inDegree[childHash]--
			if inDegree[childHash] == 0 {
				ready = append(ready, byHash[childHash])
				added = true
			}
		}
		if added {
			sortReady(ready)
		}
	}

	// Fallback in case of malformed cycles: append any remaining commits deterministically.
	if len(ordered) < len(commits) {
		inOrdered := make(map[plumbing.Hash]bool, len(ordered))
		for _, c := range ordered {
			inOrdered[c.Hash] = true
		}
		var rem []*object.Commit
		for _, c := range commits {
			if !inOrdered[c.Hash] {
				rem = append(rem, c)
			}
		}
		sortReady(rem)
		ordered = append(ordered, rem...)
	}

	return ordered
}

// ScanHistoryDiffs walks commits in topological order and scans only changed/inserted
// file blobs relative to each commit's parent without buffering all trees upfront.
func ScanHistoryDiffs(ctx context.Context, repoPath string, numWorkers int, scanner DiffScanner) ([]CommitScanResult, error) {
	if numWorkers <= 0 {
		numWorkers = runtime.NumCPU()
	}

	commits, err := collectCommits(ctx, repoPath)
	if err != nil {
		return nil, err
	}

	// Extract changed file descriptors sequentially so go-git's object storage
	// is accessed safely while scanning file streams concurrently across workers.
	type diffTask struct {
		info         CommitInfo
		files        []*object.File
		touchedPaths []string
	}

	tasks := make([]diffTask, 0, len(commits))
	for i, c := range commits {
		if err := ctx.Err(); err != nil {
			return nil, ctx.Err()
		}

		info := CommitInfo{
			Hash:       c.Hash.String(),
			Message:    c.Message,
			OrderIndex: i,
		}

		files, touched, err := collectCommitDiffFiles(ctx, c)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			continue
		}

		tasks = append(tasks, diffTask{
			info:         info,
			files:        files,
			touchedPaths: touched,
		})
	}

	resultsChan := make(chan CommitScanResult, len(tasks))
	taskChan := make(chan diffTask, len(tasks))
	var wg sync.WaitGroup

	for w := 0; w < numWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					for range taskChan {
					}
					return
				case task, ok := <-taskChan:
					if !ok {
						return
					}

					findings := scanner.ScanChangedFiles(ctx, task.info, task.files)
					for i := range findings {
						findings[i].Commit = task.info.Hash
						findings[i].Message = task.info.Message
					}

					select {
					case resultsChan <- CommitScanResult{
						Info:         task.info,
						Findings:     findings,
						TouchedPaths: task.touchedPaths,
					}:
					case <-ctx.Done():
						return
					}
				}
			}
		}()
	}

	go func() {
		for _, task := range tasks {
			select {
			case taskChan <- task:
			case <-ctx.Done():
				close(taskChan)
				return
			}
		}
		close(taskChan)
	}()

	go func() {
		wg.Wait()
		close(resultsChan)
	}()

	var allResults []CommitScanResult
	for {
		select {
		case <-ctx.Done():
			return allResults, ctx.Err()
		case res, ok := <-resultsChan:
			if !ok {
				return allResults, nil
			}
			allResults = append(allResults, res)
		}
	}
}

func collectCommitDiffFiles(ctx context.Context, c *object.Commit) ([]*object.File, []string, error) {
	tree, err := c.Tree()
	if err != nil {
		return nil, nil, err
	}

	if c.NumParents() == 0 {
		var files []*object.File
		var touched []string
		err := tree.Files().ForEach(func(f *object.File) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			files = append(files, f)
			touched = append(touched, f.Name)
			return nil
		})
		return files, touched, err
	}

	parent, err := c.Parent(0)
	if err != nil {
		return nil, nil, err
	}
	parentTree, err := parent.Tree()
	if err != nil {
		return nil, nil, err
	}

	changes, err := parentTree.DiffContext(ctx, tree)
	if err != nil {
		return nil, nil, err
	}

	var files []*object.File
	var touched []string
	for _, ch := range changes {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}

		action, err := ch.Action()
		if err != nil {
			continue
		}

		if ch.From.Name != "" {
			touched = append(touched, ch.From.Name)
		}
		if ch.To.Name != "" && ch.To.Name != ch.From.Name {
			touched = append(touched, ch.To.Name)
		}

		if action == merkletrie.Delete {
			continue
		}

		_, toFile, err := ch.Files()
		if err != nil || toFile == nil {
			continue
		}
		files = append(files, toFile)
	}

	return files, touched, nil
}

// ScanHistoryParallel scans every commit in the repository in parallel using NumCPU workers.
func ScanHistoryParallel(ctx context.Context, repoPath string, scanner CommitScanner) ([]types.Finding, error) {
	return ScanHistoryParallelWithWorkers(ctx, repoPath, 0, scanner)
}

// ScanHistoryParallelWithWorkers scans every commit in the repository in parallel using numWorkers.
func ScanHistoryParallelWithWorkers(ctx context.Context, repoPath string, numWorkers int, scanner CommitScanner) ([]types.Finding, error) {
	if numWorkers <= 0 {
		numWorkers = runtime.NumCPU()
	}

	commits, err := collectCommits(ctx, repoPath)
	if err != nil {
		return nil, err
	}

	type scanTask struct {
		commit *object.Commit
		tree   *object.Tree
		info   CommitInfo
	}

	tasks := make([]scanTask, 0, len(commits))
	for i, c := range commits {
		if err := ctx.Err(); err != nil {
			return nil, ctx.Err()
		}

		tree, err := c.Tree()
		if err != nil {
			continue
		}

		tasks = append(tasks, scanTask{
			commit: c,
			tree:   tree,
			info: CommitInfo{
				Hash:       c.Hash.String(),
				Message:    c.Message,
				OrderIndex: i,
			},
		})
	}

	type result struct {
		info     CommitInfo
		findings []types.Finding
	}

	resultsChan := make(chan result, len(tasks))
	taskChan := make(chan scanTask, len(tasks))
	var wg sync.WaitGroup

	for w := 0; w < numWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					for range taskChan {
					}
					return
				case task, ok := <-taskChan:
					if !ok {
						return
					}

					findings := scanner.ScanCommit(ctx, task.info, task.tree)
					for i := range findings {
						findings[i].Commit = task.info.Hash
						findings[i].Message = task.info.Message
					}

					select {
					case resultsChan <- result{
						info:     task.info,
						findings: findings,
					}:
					case <-ctx.Done():
						return
					}
				}
			}
		}()
	}

	go func() {
		for _, task := range tasks {
			select {
			case taskChan <- task:
			case <-ctx.Done():
				close(taskChan)
				return
			}
		}
		close(taskChan)
	}()

	go func() {
		wg.Wait()
		close(resultsChan)
	}()

	var allFindings []types.Finding
	for {
		select {
		case <-ctx.Done():
			return allFindings, ctx.Err()
		case res, ok := <-resultsChan:
			if !ok {
				return allFindings, nil
			}
			allFindings = append(allFindings, res.findings...)
		}
	}
}

// GetCommitOrder returns a map of commit hash to topological order index (oldest = 0).
func GetCommitOrder(ctx context.Context, repoPath string) (map[string]int, error) {
	commits, err := collectCommits(ctx, repoPath)
	if err != nil {
		return nil, err
	}

	orderMap := make(map[string]int, len(commits))
	for i, c := range commits {
		if err := ctx.Err(); err != nil {
			return nil, ctx.Err()
		}
		orderMap[c.Hash.String()] = i
	}

	return orderMap, nil
}
