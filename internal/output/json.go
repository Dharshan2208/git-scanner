package output

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/Dharshan2208/git-scanner/internal/metrics"
	"github.com/Dharshan2208/git-scanner/internal/types"
	"github.com/Dharshan2208/git-scanner/internal/utils"
)

// WriteJSON writes findings into a JSON report.
// All secrets are automatically sanitized before display (default behavior).
// If m is non-nil, scan performance metrics are embedded in the report.
func WriteJSON(findings []types.Finding, basePath, outputPath string, m *metrics.ScanMetrics) error {
	type ReportFinding struct {
		File    string `json:"file"`
		Type    string `json:"type"`
		Line    int    `json:"line"`
		Match   string `json:"match"`
		Commit  string `json:"commit,omitempty"`
		Message string `json:"message,omitempty"`

		// Lifecycle tracking (populated during --history scans)
		IntroducedCommit   string `json:"introduced_commit,omitempty"`
		RemovedCommit      string `json:"removed_commit,omitempty"`
		ExposureCommits    int    `json:"exposure_commits,omitempty"`
		ExposureWindow     string `json:"exposure_window,omitempty"`
		StillPresentInHEAD bool   `json:"still_present_in_head,omitempty"`
	}

	type ScanMetricsJSON struct {
		WallTimeMs      int64            `json:"wall_time_ms"`
		FilesDiscovered int64            `json:"files_discovered"`
		FilesScanned    int64            `json:"files_scanned"`
		FilesSkipped    int64            `json:"files_skipped"`
		BytesScanned    int64            `json:"bytes_scanned"`
		FindingsByType  map[string]int   `json:"findings_by_type"`
		PhaseTimingsMs  map[string]int64 `json:"phase_timings_ms,omitempty"`
	}

	report := struct {
		Repository    string           `json:"repository,omitempty"`
		ScanTime      string           `json:"scan_time"`
		TotalFindings int              `json:"total_findings"`
		Sanitized     bool             `json:"sanitized"`
		Metrics       *ScanMetricsJSON `json:"metrics,omitempty"`
		Findings      []ReportFinding  `json:"findings"`
	}{
		ScanTime:      getCurrentTime(),
		TotalFindings: len(findings),
		Sanitized:     true, // Indicates that secret values have been redacted
		Findings:      make([]ReportFinding, len(findings)),
	}

	// Populate metrics block if available
	if m != nil {
		phaseTimings := make(map[string]int64)
		for _, p := range []metrics.Phase{
			metrics.PhaseResolve,
			metrics.PhaseWalk,
			metrics.PhaseScan,
			metrics.PhaseAggregate,
			metrics.PhaseOutput,
			metrics.PhaseHistory,
			metrics.PhaseLifecycle,
		} {
			if d := m.PhaseDuration(p); d > 0 {
				phaseTimings[string(p)] = d.Milliseconds()
			}
		}

		report.Metrics = &ScanMetricsJSON{
			WallTimeMs:      m.Elapsed().Milliseconds(),
			FilesDiscovered: m.Get(metrics.FilesDiscovered),
			FilesScanned:    m.Get(metrics.FilesScanned),
			FilesSkipped:    m.Get(metrics.FilesSkipped),
			BytesScanned:    m.Get(metrics.BytesScanned),
			FindingsByType:  m.FindingsByType(),
			PhaseTimingsMs:  phaseTimings,
		}
	}

	for i, f := range findings {
		relPath, err := filepath.Rel(basePath, f.File)
		if err != nil {
			relPath = f.File
		}

		// Sanitize secret for safe display
		sanitizedMatch := utils.SanitizeSecret(f.Match)

		report.Findings[i] = ReportFinding{
			File:    relPath,
			Type:    f.Type,
			Line:    f.Line,
			Match:   sanitizedMatch,
			Commit:  f.Commit,
			Message: f.Message,

			IntroducedCommit:   f.IntroducedCommit,
			RemovedCommit:      f.RemovedCommit,
			ExposureCommits:    f.ExposureCommits,
			ExposureWindow:     f.ExposureWindow,
			StillPresentInHEAD: f.StillPresentInHEAD,
		}
	}

	// Pretty print JSON
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}

	// Write to file with owner-only permissions.
	if err := os.WriteFile(outputPath, data, 0o600); err != nil {
		return err
	}

	return nil
}

func getCurrentTime() string {
	return time.Now().Format(time.RFC3339)
}
