package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/Dharshan2208/git-scanner/cmd"
)

func main() {
	// Create a context that is cancelled on SIGINT or SIGTERM.
	// This allows graceful shutdown of in-flight scans.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := cmd.ExecuteContext(ctx); err != nil {
		if ctx.Err() != nil {
			fmt.Fprintln(os.Stderr, "\nScan cancelled by user.")
			os.Exit(130) // 128 + SIGINT(2)
		}
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
