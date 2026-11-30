package scanner

import (
	"bufio"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Dharshan2208/git-scanner/internal/detector"
)

var testEngine *detector.Engine

func TestMain(m *testing.M) {
	var err error
	testEngine, err = detector.NewEngine()
	if err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func TestScanContent_ExtractsMatchedSecretNotFullLine(t *testing.T) {
	tests := []struct {
		name      string
		line      string
		wantType  string
		wantMatch string
	}{
		{
			name:      "zero capture group signature extracts token only",
			line:      `const token = "ghp_1234567890abcdef1234567890abcdef1234"; // leaked`,
			wantType:  "GitHub Classic PAT",
			wantMatch: "ghp_1234567890abcdef1234567890abcdef1234",
		},
		{
			name:      "single capture group signature extracts secret value",
			line:      `aws_secret_access_key = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789+/=="`,
			wantType:  "AWS Secret Access Key (Env Var)",
			wantMatch: "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789+/==",
		},
		{
			name:      "two capture group signature extracts secret not key name",
			line:      `supabase_anon_key = "supersecretvalue1234567890"`,
			wantType:  "Supabase Key (Generic)",
			wantMatch: "supersecretvalue1234567890",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			findings, err := ScanContent(context.Background(), testEngine, tc.line, "config.go", "", "")
			if err != nil {
				t.Fatalf("ScanContent returned unexpected error: %v", err)
			}

			var found bool
			for _, f := range findings {
				if f.Type == tc.wantType {
					found = true
					if f.Match != tc.wantMatch {
						t.Errorf("got Match=%q, want %q", f.Match, tc.wantMatch)
					}
					if f.Match == tc.line {
						t.Errorf("Match should not equal entire line %q", tc.line)
					}
				}
			}
			if !found {
				t.Fatalf("expected finding of type %q, got %+v", tc.wantType, findings)
			}
		})
	}
}

func TestScanFile_Errors(t *testing.T) {
	t.Run("missing file returns error", func(t *testing.T) {
		_, err := ScanFile(context.Background(), testEngine, filepath.Join(t.TempDir(), "does-not-exist.go"), "", "")
		if err == nil {
			t.Fatal("expected error for missing file, got nil")
		}
	})

	t.Run("line exceeding 1MB buffer returns ErrTooLong", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "huge.txt")
		hugeLine := strings.Repeat("a", 1024*1024+10)
		if err := os.WriteFile(p, []byte(hugeLine), 0o600); err != nil {
			t.Fatal(err)
		}

		_, err := ScanFile(context.Background(), testEngine, p, "", "")
		if !errors.Is(err, bufio.ErrTooLong) {
			t.Fatalf("expected bufio.ErrTooLong, got %v", err)
		}
	})
}
