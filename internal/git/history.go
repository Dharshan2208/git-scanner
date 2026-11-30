package git

import (
	"context"
	"fmt"
	"runtime"
	"sync"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/Dharshan2208/git-scanner/internal/types"
)

// CommitInfo contains metadata about a commit.
type CommitInfo struct {
	Hash       string
	Message    string
	OrderIndex int // Position in history (0 = oldest, for lifecycle tracking)
}

// CommitScanner is implemented by types that know how to scan a single commit's tree.
type CommitScanner interface {
	ScanCommit(ctx context.Context, info CommitInfo, tree *object.Tree) []types.Finding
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

	var commits []*object.Commit
	if err := iter.ForEach(func(c *object.Commit) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		commits = append(commits, c)
		return nil
	}); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}

	return commits, nil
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

	numCommits := len(commits)

	type scanTask struct {
		commit *object.Commit
		tree   *object.Tree
		info   CommitInfo
	}

	tasks := make([]scanTask, 0, numCommits)
	for i := len(commits) - 1; i >= 0; i-- {
		if err := ctx.Err(); err != nil {
			return nil, ctx.Err()
		}

		c := commits[i]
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
				OrderIndex: numCommits - 1 - i,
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

// GetCommitOrder returns a map of commit hash to order index (oldest = 0).
func GetCommitOrder(ctx context.Context, repoPath string) (map[string]int, error) {
	commits, err := collectCommits(ctx, repoPath)
	if err != nil {
		return nil, err
	}

	orderMap := make(map[string]int, len(commits))
	numCommits := len(commits)

	for i := len(commits) - 1; i >= 0; i-- {
		if err := ctx.Err(); err != nil {
			return nil, ctx.Err()
		}
		orderMap[commits[i].Hash.String()] = numCommits - 1 - i
	}

	return orderMap, nil
}
