package cmd

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/Dharshan2208/git-scanner/internal/engine"
	"github.com/Dharshan2208/git-scanner/internal/metrics"
	"github.com/Dharshan2208/git-scanner/internal/output"
	"github.com/spf13/cobra"
)

type scanOptions struct {
	localPath  string
	repoURL    string
	outputFile string
	format     string
	history    bool
}

func newScanCmd() *cobra.Command {
	opts := &scanOptions{}

	cmd := &cobra.Command{
		Use:   "scan",
		Short: "Scan a repository for secrets and APIs",
		RunE: RunWithContext(func(ctx context.Context, _ *cobra.Command, _ []string) error {
			return runScan(ctx, opts)
		}),
	}

	cmd.Flags().StringVar(&opts.localPath, "local", "", "Local directory to scan")
	cmd.Flags().StringVar(&opts.repoURL, "repo", "", "Git repository URL")
	cmd.Flags().StringVar(&opts.outputFile, "output", "", "Path to save report (e.g. report.md)")
	cmd.Flags().StringVar(&opts.format, "format", "markdown", "Output format: markdown or json")
	cmd.Flags().BoolVar(&opts.history, "history", false, "Scan git commit history")

	return cmd
}

func runScan(ctx context.Context, opts *scanOptions) error {
	if opts.repoURL != "" && opts.localPath != "" {
		return fmt.Errorf("cannot specify both --repo and --local")
	}

	var input string
	switch {
	case opts.repoURL != "":
		input = opts.repoURL
	case opts.localPath != "":
		input = opts.localPath
	default:
		return fmt.Errorf("provide --local <path> or --repo <url>")
	}

	if err := output.ValidateFormat(opts.format); err != nil {
		return err
	}

	m := metrics.New()
	m.StartScan()

	res, err := engine.Run(ctx, engine.Config{
		Input:    input,
		History:  opts.history,
		Progress: os.Stderr,
	}, m)
	if err != nil {
		return err
	}

	if res.WalkErr != nil {
		log.Printf("Warning: walker encountered errors (partial results may be returned): %v", res.WalkErr)
	}

	fmt.Println("Resolved Path : ", res.TargetPath)

	m.StartPhase(metrics.PhaseOutput)
	output.PrintFindings(os.Stdout, res.Findings, res.TargetPath)
	if err := output.SaveReport(res.Findings, res.TargetPath, opts.outputFile, opts.format, m); err != nil {
		return err
	}
	if opts.outputFile != "" {
		fmt.Printf("Report saved to: %s\n", opts.outputFile)
	}
	m.EndPhase(metrics.PhaseOutput)

	m.Finish()
	fmt.Println()
	fmt.Println(m.Summary())
	return nil
}
