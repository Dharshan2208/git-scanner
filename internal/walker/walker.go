package walker

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/Dharshan2208/git-scanner/internal/config"
	"github.com/Dharshan2208/git-scanner/internal/metrics"
	"github.com/Dharshan2208/git-scanner/internal/worker"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// Default filtering sets exposed for inspection and overrides.
var (
	ValidExt  = config.DefaultExtensions()
	SkipDirs  = config.DefaultSkipDirs()
	SkipFiles = config.DefaultSkipFiles()
)

// Filter controls which directories, filenames, extensions, and ignore patterns are scanned.
type Filter struct {
	Extensions      map[string]bool
	SkipDirs        map[string]bool
	SkipFiles       map[string]bool
	ExcludePatterns []string
}

// DefaultFilter returns a Filter populated with the default inclusion and exclusion sets.
func DefaultFilter() Filter {
	return Filter{
		Extensions: ValidExt,
		SkipDirs:   SkipDirs,
		SkipFiles:  SkipFiles,
	}
}

func (f Filter) normalized() Filter {
	if f.Extensions == nil {
		f.Extensions = ValidExt
	}
	if f.SkipDirs == nil {
		f.SkipDirs = SkipDirs
	}
	if f.SkipFiles == nil {
		f.SkipFiles = SkipFiles
	}
	return f
}

// Walk traverses root using DefaultFilter and sends valid file paths to jobs.
func Walk(ctx context.Context, root string, jobs chan<- worker.Job, m *metrics.ScanMetrics) error {
	return WalkWithFilter(ctx, root, DefaultFilter(), jobs, m)
}

// WalkWithFilter traverses root using filter and sends valid file paths to jobs.
// It respects ctx cancellation and closes jobs after WalkDir completes.
func WalkWithFilter(ctx context.Context, root string, filter Filter, jobs chan<- worker.Job, m *metrics.ScanMetrics) error {
	defer close(jobs)
	filter = filter.normalized()

	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			return err
		}

		relPath, relErr := filepath.Rel(root, path)
		if relErr != nil {
			relPath = path
		}

		if d.IsDir() {
			if path != root && (filter.SkipDirs[d.Name()] || config.ShouldExclude(relPath, filter.ExcludePatterns)) {
				return filepath.SkipDir
			}
			return nil
		}

		if filter.SkipFiles[d.Name()] || config.ShouldExclude(relPath, filter.ExcludePatterns) {
			if m != nil {
				m.Inc(metrics.FilesSkipped)
			}
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		if filter.Extensions[ext] {
			if m != nil {
				m.Inc(metrics.FilesDiscovered)
			}
			select {
			case jobs <- worker.Job{FilePath: path}:
			case <-ctx.Done():
				return ctx.Err()
			}
		} else if m != nil {
			m.Inc(metrics.FilesSkipped)
		}

		return nil
	})
}

// CollectJobsFromTree collects all scannable jobs from a git tree using DefaultFilter.
func CollectJobsFromTree(ctx context.Context, tree *object.Tree, basePath string) ([]worker.Job, error) {
	return CollectJobsFromTreeWithFilter(ctx, tree, basePath, DefaultFilter())
}

// CollectJobsFromTreeWithFilter collects scannable jobs from a git tree matching filter.
func CollectJobsFromTreeWithFilter(ctx context.Context, tree *object.Tree, basePath string, filter Filter) ([]worker.Job, error) {
	filter = filter.normalized()
	var jobs []worker.Job
	err := tree.Files().ForEach(func(f *object.File) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if job, ok := createJobFromGitFile(f, basePath, filter); ok {
			jobs = append(jobs, job)
		}
		return nil
	})
	return jobs, err
}

// ShouldScanGitFile reports whether a git object.File passes directory, filename,
// extension, exclude-pattern, and size filters without reading its blob contents.
func ShouldScanGitFile(f *object.File, filter Filter) bool {
	if f == nil {
		return false
	}
	filter = filter.normalized()

	for _, part := range strings.Split(f.Name, "/") {
		if filter.SkipDirs[part] {
			return false
		}
	}

	if config.ShouldExclude(f.Name, filter.ExcludePatterns) {
		return false
	}

	baseName := filepath.Base(f.Name)
	if filter.SkipFiles[baseName] {
		return false
	}

	ext := strings.ToLower(filepath.Ext(f.Name))
	if !filter.Extensions[ext] {
		return false
	}

	return f.Size <= 500*1024
}

func createJobFromGitFile(f *object.File, basePath string, filter Filter) (worker.Job, bool) {
	if !ShouldScanGitFile(f, filter) {
		return worker.Job{}, false
	}

	content, err := f.Contents()
	if err != nil {
		return worker.Job{}, false
	}

	return worker.Job{
		FilePath: filepath.Join(basePath, f.Name),
		Content:  content,
	}, true
}
