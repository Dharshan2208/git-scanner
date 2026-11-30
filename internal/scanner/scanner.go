package scanner

import (
	"bufio"
	"context"
	"fmt"
	"io"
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

// Scanner scans files and streams for secret matches using a configured detector engine.
type Scanner struct {
	engine           *detector.Engine
	entropyThreshold float64
}

// New constructs a Scanner with the given detector engine and entropy threshold.
// If entropyThreshold <= 0, detector.DefaultEntropyThreshold is used.
func New(eng *detector.Engine, entropyThreshold float64) (*Scanner, error) {
	if eng == nil {
		return nil, fmt.Errorf("detector engine is nil")
	}
	if entropyThreshold <= 0 {
		entropyThreshold = detector.DefaultEntropyThreshold
	}
	return &Scanner{
		engine:           eng,
		entropyThreshold: entropyThreshold,
	}, nil
}

func extractSecretMatch(submatches []string) string {
	for i := len(submatches) - 1; i >= 1; i-- {
		if submatches[i] != "" {
			return submatches[i]
		}
	}
	return submatches[0]
}

func (sc *Scanner) scanLines(ctx context.Context, s *bufio.Scanner, filePath, commit, message string) ([]types.Finding, error) {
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
		for _, sig := range sc.engine.Signatures {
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
		for _, match := range detector.FindHighEntropyWithThreshold(line, sc.entropyThreshold) {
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
func (sc *Scanner) ScanFile(ctx context.Context, filePath, commit, message string) ([]types.Finding, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", filePath, err)
	}
	defer file.Close()

	return sc.scanLines(ctx, bufio.NewScanner(file), filePath, commit, message)
}

// ScanReader streams lines from r without buffering the entire file into a string.
func (sc *Scanner) ScanReader(ctx context.Context, r io.Reader, virtualPath, commit, message string) ([]types.Finding, error) {
	return sc.scanLines(ctx, bufio.NewScanner(r), virtualPath, commit, message)
}

// ScanContent scans in-memory content.
func (sc *Scanner) ScanContent(ctx context.Context, content, virtualPath, commit, message string) ([]types.Finding, error) {
	return sc.ScanReader(ctx, strings.NewReader(content), virtualPath, commit, message)
}

// ScanFile scans a file on disk using the default entropy threshold.
func ScanFile(ctx context.Context, eng *detector.Engine, filePath, commit, message string) ([]types.Finding, error) {
	sc, err := New(eng, detector.DefaultEntropyThreshold)
	if err != nil {
		return nil, err
	}
	return sc.ScanFile(ctx, filePath, commit, message)
}

// ScanContent scans in-memory content using the default entropy threshold.
func ScanContent(ctx context.Context, eng *detector.Engine, content, virtualPath, commit, message string) ([]types.Finding, error) {
	sc, err := New(eng, detector.DefaultEntropyThreshold)
	if err != nil {
		return nil, err
	}
	return sc.ScanContent(ctx, content, virtualPath, commit, message)
}
