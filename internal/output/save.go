package output

import (
	"fmt"
	"strings"

	"github.com/Dharshan2208/git-scanner/internal/metrics"
	"github.com/Dharshan2208/git-scanner/internal/types"
)

// ValidateFormat checks whether format is a supported report output format.
func ValidateFormat(format string) error {
	switch strings.ToLower(format) {
	case "", "markdown", "md", "json":
		return nil
	default:
		return fmt.Errorf("unknown format %q: supported formats are markdown, json", format)
	}
}

// SaveReport writes findings to an output file.
// If m is non-nil, JSON reports include scan performance metrics.
func SaveReport(findings []types.Finding, basePath, outputPath, format string, m *metrics.ScanMetrics) error {
	if outputPath == "" {
		return nil
	}

	switch strings.ToLower(format) {
	case "json":
		if err := WriteJSON(findings, basePath, outputPath, m); err != nil {
			return fmt.Errorf("write JSON report %q: %w", outputPath, err)
		}
		fmt.Printf("JSON report saved to: %s\n", outputPath)
		return nil

	case "markdown", "md", "":
		if err := WriteMarkdown(findings, basePath, outputPath); err != nil {
			return fmt.Errorf("write markdown report %q: %w", outputPath, err)
		}
		fmt.Printf("Markdown report saved to: %s\n", outputPath)
		return nil

	default:
		return fmt.Errorf("unknown format %q: supported formats are markdown, json", format)
	}
}
