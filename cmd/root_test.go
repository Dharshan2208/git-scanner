package cmd

import (
	"bytes"
	"context"
	"testing"
)

func TestRootCommand_HelpAndUnknownFlag(t *testing.T) {
	t.Run("help succeeds", func(t *testing.T) {
		root := newRootCmd()
		var buf bytes.Buffer
		root.SetOut(&buf)
		root.SetErr(&buf)
		root.SetArgs([]string{"--help"})

		if err := root.ExecuteContext(context.Background()); err != nil {
			t.Fatalf("--help failed: %v", err)
		}
	})

	t.Run("unknown flag returns error", func(t *testing.T) {
		root := newRootCmd()
		var buf bytes.Buffer
		root.SetOut(&buf)
		root.SetErr(&buf)
		root.SetArgs([]string{"scan", "--no-such-flag"})

		if err := root.ExecuteContext(context.Background()); err == nil {
			t.Fatal("expected error for unknown flag")
		}
	})
}
