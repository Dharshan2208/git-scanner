package scanner

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/Dharshan2208/git-scanner/internal/detector"
	"github.com/Dharshan2208/git-scanner/internal/types"
)

const (
	initialScanBufSize = 64 * 1024
	maxScanTokenSize   = 1024 * 1024
)

var scanBufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, initialScanBufSize)
		return &buf
	},
}

func extractSecretMatch(submatches []string) string {
	for i := len(submatches) - 1; i >= 1; i-- {
		if submatches[i] != "" {
			return submatches[i]
		}
	}
	return submatches[0]
}

func scanLines(ctx context.Context, eng *detector.Engine, s *bufio.Scanner, filePath, commit, message string) ([]types.Finding, error) {
	if eng == nil {
		return nil, fmt.Errorf("detector engine is nil")
	}

	var findings []types.Finding

	// Reuse initial 64KB scanner buffers across files to reduce GC pressure.
	bufPtr := scanBufPool.Get().(*[]byte)
	defer scanBufPool.Put(bufPtr)
	s.Buffer((*bufPtr)[:0], maxScanTokenSize)

	lineNum := 1
	for s.Scan() {
		if err := ctx.Err(); err != nil {
			return findings, err
		}

		line := s.Text()

		// 1. Signature-based detection.
		for _, sig := range eng.Signatures {
			if !sig.Regex.MatchString(line) {
				continue
			}
			for _, match := range sig.Regex.FindAllStringSubmatch(line, -1) {
				findings = append(findings, types.Finding{
					File:    filePath,
					Line:    lineNum,
					Type:    sig.Name,
					Match:   extractSecretMatch(match),
					Commit:  commit,
					Message: message,
				})
			}
		}

		// 2. Keyword-based detection.
		for _, match := range detector.FindKeywordBased(line) {
			findings = append(findings, types.Finding{
				File:    filePath,
				Line:    lineNum,
				Type:    "Keyword Secret",
				Match:   match,
				Commit:  commit,
				Message: message,
			})
		}

		// 3. Entropy-based detection.
		for _, match := range detector.FindHighEntropy(line) {
			findings = append(findings, types.Finding{
				File:    filePath,
				Line:    lineNum,
				Type:    "High Entropy String",
				Match:   match,
				Commit:  commit,
				Message: message,
			})
		}

		lineNum++
	}

	if err := s.Err(); err != nil {
		return findings, fmt.Errorf("scan %s: %w", filePath, err)
	}

	return findings, nil
}

// ScanFile scans a file on disk and returns any detected findings.
func ScanFile(ctx context.Context, eng *detector.Engine, filePath, commit, message string) ([]types.Finding, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", filePath, err)
	}
	defer file.Close()

	return scanLines(ctx, eng, bufio.NewScanner(file), filePath, commit, message)
}

// ScanContent scans in-memory content (used for git history trees where files are not checked out).
func ScanContent(ctx context.Context, eng *detector.Engine, content, virtualPath, commit, message string) ([]types.Finding, error) {
	return scanLines(ctx, eng, bufio.NewScanner(strings.NewReader(content)), virtualPath, commit, message)
}
