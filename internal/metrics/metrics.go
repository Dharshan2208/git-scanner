// Package metrics provides lightweight, production-oriented scan instrumentation.
//
// Usage:
//
//	m := metrics.New()
//	m.StartScan()
//
//	m.StartPhase(metrics.PhaseWalk)
//	// ... walk ...
//	m.EndPhase(metrics.PhaseWalk)
//
//	m.Inc(metrics.FilesDiscovered)
//	m.AddFindings("Signature Match", 3)
//
//	m.Finish()
//	fmt.Print(m.Summary())
package metrics

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Phase labels for the scan pipeline.
type Phase string

const (
	PhaseResolve   Phase = "resolve"
	PhaseWalk      Phase = "walk"
	PhaseScan      Phase = "scan"
	PhaseAggregate Phase = "aggregate"
	PhaseOutput    Phase = "output"
	PhaseHistory   Phase = "history"
	PhaseLifecycle Phase = "lifecycle"
)

// Counter keys exposed for use in instrumentation points.
type Counter string

const (
	FilesDiscovered Counter = "files_discovered"
	FilesScanned    Counter = "files_scanned"
	FilesSkipped    Counter = "files_skipped"
	BytesScanned    Counter = "bytes_scanned"
	CommitsScanned  Counter = "commits_scanned"
	CommitsSkipped  Counter = "commits_skipped"
	FindingsDeduped Counter = "findings_deduped"
)

// ScanMetrics collects timing, counters, and findings breakdown for a single
// scan run. It is created in cmd/scan.go and passed by pointer through the
// pipeline. Ownership rules:
//
//   - Phase timers are touched only by the orchestrating goroutine (cmd package).
//   - Counters (Inc, Add) are safe for concurrent worker access via atomic ops.
//   - Findings breakdown (AddFindings) is intended for the single aggregator
//     goroutine and does not require locking.
type ScanMetrics struct {
	// --- timing ---
	scanStarted  time.Time
	scanFinished time.Time
	phaseMu      sync.Mutex
	phaseStarted map[Phase]time.Time
	phaseElapsed map[Phase]time.Duration

	// --- concurrent counters (atomic) ---
	filesDiscovered atomic.Int64
	filesScanned    atomic.Int64
	filesSkipped    atomic.Int64
	bytesScanned    atomic.Int64
	commitsScanned  atomic.Int64
	commitsSkipped  atomic.Int64
	findingsDeduped atomic.Int64

	// --- findings (aggregator goroutine only) ---
	findingsByType map[string]int
	findingsTotal  int
}

// New creates a new ScanMetrics with initialized maps.
func New() *ScanMetrics {
	return &ScanMetrics{
		phaseStarted:   make(map[Phase]time.Time),
		phaseElapsed:   make(map[Phase]time.Duration),
		findingsByType: make(map[string]int),
	}
}

// ---------------------------------------------------------------------------
// Lifecycle
// ---------------------------------------------------------------------------

// StartScan records the start of the entire scan.
func (m *ScanMetrics) StartScan() {
	m.scanStarted = time.Now()
}

// Finish records the end of the entire scan.
func (m *ScanMetrics) Finish() {
	m.scanFinished = time.Now()
}

// AddTotalElapsed manually records total elapsed (used when phases are
// tracked individually but total was started at a different point).
func (m *ScanMetrics) AddTotalElapsed(d time.Duration) {
	m.scanFinished = m.scanStarted.Add(d)
}

// Elapsed returns the total wall-clock duration of the scan.
func (m *ScanMetrics) Elapsed() time.Duration {
	if m.scanFinished.IsZero() {
		return time.Since(m.scanStarted)
	}
	return m.scanFinished.Sub(m.scanStarted)
}

// ---------------------------------------------------------------------------
// Phase timing
// ---------------------------------------------------------------------------

// StartPhase records the start time of a pipeline phase (resolve, walk, etc.).
// It is an error to start a phase that is already started.
func (m *ScanMetrics) StartPhase(p Phase) {
	m.phaseMu.Lock()
	defer m.phaseMu.Unlock()
	m.phaseStarted[p] = time.Now()
}

// EndPhase records the end time of a pipeline phase. If the phase was not
// started this is a no-op.
func (m *ScanMetrics) EndPhase(p Phase) {
	m.phaseMu.Lock()
	defer m.phaseMu.Unlock()
	start, ok := m.phaseStarted[p]
	if !ok {
		return
	}
	m.phaseElapsed[p] = time.Since(start)
	delete(m.phaseStarted, p)
}

// PhaseDuration returns the elapsed time for a completed phase.
func (m *ScanMetrics) PhaseDuration(p Phase) time.Duration {
	m.phaseMu.Lock()
	defer m.phaseMu.Unlock()
	return m.phaseElapsed[p]
}

// ---------------------------------------------------------------------------
// Counters (concurrent-safe)
// ---------------------------------------------------------------------------

// Inc increments a named counter by 1.
func (m *ScanMetrics) Inc(c Counter) {
	switch c {
	case FilesDiscovered:
		m.filesDiscovered.Add(1)
	case FilesScanned:
		m.filesScanned.Add(1)
	case FilesSkipped:
		m.filesSkipped.Add(1)
	case CommitsScanned:
		m.commitsScanned.Add(1)
	case CommitsSkipped:
		m.commitsSkipped.Add(1)
	case FindingsDeduped:
		m.findingsDeduped.Add(1)
	}
}

// AddBytes atomically adds n to the bytes scanned counter.
func (m *ScanMetrics) AddBytes(n int64) {
	m.bytesScanned.Add(n)
}

// ---------------------------------------------------------------------------
// Findings breakdown (single-goroutine: call from aggregator)
// ---------------------------------------------------------------------------

// AddFindings records findings by detector type. Intended to be called from
// the aggregator goroutine (not concurrent).
func (m *ScanMetrics) AddFindings(detectorType string, count int) {
	m.findingsByType[detectorType] += count
	m.findingsTotal += count
}

// FindingsTotal returns the total number of unique findings.
func (m *ScanMetrics) FindingsTotal() int {
	return m.findingsTotal
}

// FindingsByType returns a copy of the findings-by-detector-type breakdown.
func (m *ScanMetrics) FindingsByType() map[string]int {
	out := make(map[string]int, len(m.findingsByType))
	for k, v := range m.findingsByType {
		out[k] = v
	}
	return out
}

// ---------------------------------------------------------------------------
// Counter reads
// ---------------------------------------------------------------------------

// Get returns the current value of a counter.
func (m *ScanMetrics) Get(c Counter) int64 {
	switch c {
	case FilesDiscovered:
		return m.filesDiscovered.Load()
	case FilesScanned:
		return m.filesScanned.Load()
	case FilesSkipped:
		return m.filesSkipped.Load()
	case BytesScanned:
		return m.bytesScanned.Load()
	case CommitsScanned:
		return m.commitsScanned.Load()
	case CommitsSkipped:
		return m.commitsSkipped.Load()
	case FindingsDeduped:
		return m.findingsDeduped.Load()
	default:
		return 0
	}
}

// ---------------------------------------------------------------------------
// Summary
// ---------------------------------------------------------------------------

// Summary returns a formatted performance summary string.
func (m *ScanMetrics) Summary() string {
	var b strings.Builder

	elapsed := m.Elapsed()
	filesScanned := m.Get(FilesScanned)
	filesDiscovered := m.Get(FilesDiscovered)
	filesSkipped := m.Get(FilesSkipped)
	bytesScanned := m.Get(BytesScanned)
	findingsTotal := m.FindingsTotal()

	b.WriteString(strings.Repeat("─", 56) + "\n")
	b.WriteString("  SCAN SUMMARY\n")
	b.WriteString(strings.Repeat("─", 56) + "\n")

	// Timing
	b.WriteString(fmt.Sprintf("  Wall time       : %v\n", elapsed))
	for _, phase := range []Phase{
		PhaseResolve,
		PhaseWalk,
		PhaseScan,
		PhaseAggregate,
		PhaseHistory,
		PhaseLifecycle,
		PhaseOutput,
	} {
		if d := m.PhaseDuration(phase); d > 0 {
			b.WriteString(fmt.Sprintf("    ├─ %-10s : %v\n", phase, d))
		}
	}

	// Throughput
	b.WriteString("  Throughput      : ")
	if elapsed > 0 && filesScanned > 0 {
		b.WriteString(fmt.Sprintf("%.0f files/s\n", float64(filesScanned)/elapsed.Seconds()))
	} else {
		b.WriteString("—\n")
	}

	b.WriteString("  Files\n")
	b.WriteString(fmt.Sprintf("    Discovered : %d\n", filesDiscovered))
	b.WriteString(fmt.Sprintf("    Scanned    : %d\n", filesScanned))
	b.WriteString(fmt.Sprintf("    Skipped    : %d\n", filesSkipped))
	if bytesScanned > 0 {
		b.WriteString(fmt.Sprintf("    Data       : %s\n", byteSize(bytesScanned)))
	}

	b.WriteString(fmt.Sprintf("  Findings        : %d\n", findingsTotal))
	if len(m.findingsByType) > 0 {
		// Sort detector types for deterministic output
		types := make([]string, 0, len(m.findingsByType))
		for t := range m.findingsByType {
			types = append(types, t)
		}
		sort.Strings(types)
		for _, t := range types {
			b.WriteString(fmt.Sprintf("    ├─ %-20s: %d\n", t, m.findingsByType[t]))
		}
	}

	// History-specific
	if commits := m.Get(CommitsScanned); commits > 0 {
		b.WriteString(fmt.Sprintf("  Commits scanned : %d\n", commits))
		if skipped := m.Get(CommitsSkipped); skipped > 0 {
			b.WriteString(fmt.Sprintf("  Commits skipped : %d\n", skipped))
		}
	}

	b.WriteString(strings.Repeat("─", 56))
	return b.String()
}

// byteSize formats bytes into a human-readable string.
func byteSize(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}
