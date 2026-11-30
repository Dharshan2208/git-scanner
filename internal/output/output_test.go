package output

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Dharshan2208/git-scanner/internal/metrics"
	"github.com/Dharshan2208/git-scanner/internal/types"
)

func TestPrintFindings(t *testing.T) {
	base := "/repo"
	findings := []types.Finding{
		{
			File:    "/repo/src/app.go",
			Line:    12,
			Type:    "GitHub Classic PAT",
			Match:   "ghp_1234567890abcdef1234567890abcdef1234",
			Commit:  "abcdef1234567890",
			Message: "add token",
		},
	}

	var buf bytes.Buffer
	PrintFindings(&buf, findings, base)
	out := buf.String()

	for _, want := range []string{"src/app.go", "GitHub Classic PAT", "Line : 12", "ghp_1234...1234", "abcdef12", "Total findings : 1"} {
		if !strings.Contains(out, want) {
			t.Errorf("PrintFindings output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "ghp_1234567890abcdef1234567890abcdef1234") {
		t.Errorf("PrintFindings leaked unsanitized secret:\n%s", out)
	}
}

func TestWriteJSON_AndWriteMarkdown(t *testing.T) {
	dir := t.TempDir()
	findings := []types.Finding{
		{
			File:               filepath.Join(dir, "main.go"),
			Line:               4,
			Type:               "GitHub Classic PAT",
			Match:              "ghp_1234567890abcdef1234567890abcdef1234",
			Commit:             "1111222233334444",
			Message:            "init",
			IntroducedCommit:   "1111222233334444",
			ExposureCommits:    2,
			ExposureWindow:     "Exposed for 2 commits (still present in HEAD)",
			StillPresentInHEAD: true,
		},
	}

	m := metrics.New()
	m.StartScan()
	m.Inc(metrics.FilesScanned)
	m.AddBytes(120)
	m.AddFindings("GitHub Classic PAT", 1)
	m.Finish()

	jsonPath := filepath.Join(dir, "out.json")
	if err := WriteJSON(findings, dir, jsonPath, m); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	raw, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("ReadFile JSON: %v", err)
	}
	var parsed struct {
		Repository    string `json:"repository"`
		TotalFindings int    `json:"total_findings"`
		Sanitized     bool   `json:"sanitized"`
		Metrics       struct {
			FilesScanned int64 `json:"files_scanned"`
			BytesScanned int64 `json:"bytes_scanned"`
		} `json:"metrics"`
		Findings []struct {
			File  string `json:"file"`
			Match string `json:"match"`
		} `json:"findings"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("invalid JSON output: %v\n%s", err, string(raw))
	}
	if parsed.Repository != dir || parsed.TotalFindings != 1 || !parsed.Sanitized || parsed.Metrics.FilesScanned != 1 || parsed.Metrics.BytesScanned != 120 {
		t.Fatalf("unexpected JSON payload: %+v", parsed)
	}
	if parsed.Findings[0].File != "main.go" || parsed.Findings[0].Match != "ghp_1234...1234" {
		t.Fatalf("unexpected finding in JSON: %+v", parsed.Findings[0])
	}

	mdPath := filepath.Join(dir, "out.md")
	if err := WriteMarkdown(findings, dir, mdPath); err != nil {
		t.Fatalf("WriteMarkdown: %v", err)
	}
	mdBytes, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("ReadFile Markdown: %v", err)
	}
	md := string(mdBytes)
	for _, want := range []string{"# Git Scanner Report", "## GitHub Classic PAT", "`main.go`", "`ghp_1234...1234`", "(still present in HEAD)"} {
		if !strings.Contains(md, want) {
			t.Errorf("Markdown output missing %q:\n%s", want, md)
		}
	}

	emptyMD := filepath.Join(dir, "empty.md")
	if err := WriteMarkdown(nil, dir, emptyMD); err != nil {
		t.Fatalf("WriteMarkdown empty: %v", err)
	}
	emptyBytes, err := os.ReadFile(emptyMD)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(emptyBytes), "No secrets found.") {
		t.Errorf("expected empty message, got %q", string(emptyBytes))
	}
}
