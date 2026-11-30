package aggregator

import (
	"context"
	"testing"

	"github.com/Dharshan2208/git-scanner/internal/metrics"
	"github.com/Dharshan2208/git-scanner/internal/types"
)

func TestAggregate_CancelDoesNotDoubleCountMetrics(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	results := make(chan types.Finding) // unbuffered for deterministic handoff

	m := metrics.New()
	done := make(chan []types.Finding, 1)
	go func() {
		done <- Aggregate(ctx, results, m)
	}()

	results <- types.Finding{File: "a.go", Line: 1, Type: "GitHub Classic PAT", Match: "ghp_abc"}
	results <- types.Finding{File: "b.go", Line: 2, Type: "GitHub Classic PAT", Match: "ghp_def"}
	// Duplicate finding guarantees item 2 finished processing before send returns.
	results <- types.Finding{File: "b.go", Line: 2, Type: "GitHub Classic PAT", Match: "ghp_def"}
	cancel()

	findings := <-done

	if len(findings) != 2 {
		t.Fatalf("expected 2 findings, got %d", len(findings))
	}
	if got := m.FindingsTotal(); got != 2 {
		t.Fatalf("FindingsTotal = %d, want 2 (cancelled findings must not be double-counted)", got)
	}
	if _, hasCancelledKey := m.FindingsByType()["(cancelled)"]; hasCancelledKey {
		t.Fatal("unexpected (cancelled) entry in FindingsByType")
	}
}
