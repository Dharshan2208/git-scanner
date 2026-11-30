package repo

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	git "github.com/go-git/go-git/v5"
)

// ResolveOptions configures how remote repositories are cloned.
type ResolveOptions struct {
	Shallow  bool
	Progress io.Writer
}

// Resolve accepts a local path or remote repository URL and returns a local
// directory path along with a cleanup function.
func Resolve(ctx context.Context, input string, opts ResolveOptions) (string, func() error, error) {
	isRemote := strings.HasPrefix(input, "http://") ||
		strings.HasPrefix(input, "https://") ||
		strings.HasPrefix(input, "git@") ||
		strings.HasPrefix(input, "ssh://")

	if isRemote {
		if err := ctx.Err(); err != nil {
			return "", nil, fmt.Errorf("resolve cancelled: %w", err)
		}

		tempDir, err := os.MkdirTemp("", "git-scanner-*")
		if err != nil {
			return "", nil, fmt.Errorf("create temp dir: %w", err)
		}

		cloneOpts := &git.CloneOptions{
			URL:      input,
			Progress: opts.Progress,
		}
		if opts.Shallow {
			cloneOpts.Depth = 1
			cloneOpts.SingleBranch = true
		}

		if _, err := git.PlainCloneContext(ctx, tempDir, false, cloneOpts); err != nil {
			_ = os.RemoveAll(tempDir)
			if ctx.Err() != nil {
				return "", nil, ctx.Err()
			}
			return "", nil, fmt.Errorf("clone repository %q: %w", input, err)
		}

		cleanup := func() error {
			return os.RemoveAll(tempDir)
		}
		return tempDir, cleanup, nil
	}

	if _, err := os.Stat(input); err != nil {
		return "", nil, fmt.Errorf("stat local path %q: %w", input, err)
	}

	return input, func() error { return nil }, nil
}
