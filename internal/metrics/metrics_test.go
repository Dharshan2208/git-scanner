package metrics

import (
	"strings"
	"sync"
	"testing"
	"time"
)

func TestScanMetrics_CountersPhasesAndSummary(t *testing.T) {
	m := New()
	m.StartScan()

	m.StartPhase(PhaseResolve)
	time.Sleep(time.Millisecond)
	m.EndPhase(PhaseResolve)

	if m.PhaseDuration(PhaseResolve) <= 0 {
		t.Errorf("expected positive PhaseResolve duration")
	}
	// Ending an unstarted phase must be a no-op.
	m.EndPhase(PhaseLifecycle)
	if m.PhaseDuration(PhaseLifecycle) != 0 {
		t.Errorf("expected 0 duration for unstarted phase")
	}

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.Inc(FilesDiscovered)
			m.Inc(FilesScanned)
			m.Inc(FilesSkipped)
			m.Inc(CommitsScanned)
			m.Inc(CommitsSkipped)
			m.Inc(FindingsDeduped)
			m.AddBytes(128)
		}()
	}
	wg.Wait()

	if got := m.Get(FilesDiscovered); got != 10 {
		t.Errorf("FilesDiscovered = %d, want 10", got)
	}
	if got := m.Get(FilesScanned); got != 10 {
		t.Errorf("FilesScanned = %d, want 10", got)
	}
	if got := m.Get(FilesSkipped); got != 10 {
		t.Errorf("FilesSkipped = %d, want 10", got)
	}
	if got := m.Get(CommitsScanned); got != 10 {
		t.Errorf("CommitsScanned = %d, want 10", got)
	}
	if got := m.Get(CommitsSkipped); got != 10 {
		t.Errorf("CommitsSkipped = %d, want 10", got)
	}
	if got := m.Get(FindingsDeduped); got != 10 {
		t.Errorf("FindingsDeduped = %d, want 10", got)
	}
	if got := m.Get(BytesScanned); got != 1280 {
		t.Errorf("BytesScanned = %d, want 1280", got)
	}
	if got := m.Get(Counter("unknown")); got != 0 {
		t.Errorf("unknown counter = %d, want 0", got)
	}

	m.AddFindings("GitHub Classic PAT", 2)
	m.AddFindings("Keyword Secret", 1)
	if got := m.FindingsTotal(); got != 3 {
		t.Errorf("FindingsTotal = %d, want 3", got)
	}
	byType := m.FindingsByType()
	byType["mutated"] = 99
	if _, ok := m.FindingsByType()["mutated"]; ok {
		t.Errorf("FindingsByType should return a defensive copy")
	}

	m.StartPhase(PhaseLifecycle)
	time.Sleep(time.Millisecond)
	m.EndPhase(PhaseLifecycle)
	m.Finish()

	if m.Elapsed() <= 0 {
		t.Errorf("expected positive Elapsed duration")
	}

	summary := m.Summary()
	for _, want := range []string{"SCAN SUMMARY", "resolve", "lifecycle", "1.2 KB", "GitHub Classic PAT", "Commits scanned : 10"} {
		if !strings.Contains(summary, want) {
			t.Errorf("Summary missing %q:\n%s", want, summary)
		}
	}
}
