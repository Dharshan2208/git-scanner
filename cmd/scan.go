package cmd

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/Dharshan2208/git-scanner/internal/config"
	"github.com/Dharshan2208/git-scanner/internal/engine"
	"github.com/Dharshan2208/git-scanner/internal/metrics"
	"github.com/Dharshan2208/git-scanner/internal/output"
	"github.com/spf13/cobra"
)

// FindingsError is returned when --fail-on-findings is enabled and secrets are detected.
type FindingsError struct {
	Count int
}

func (e FindingsError) Error() string {
	return fmt.Sprintf("scan found %d potential secret(s)", e.Count)
}

type scanOptions struct {
	cfg     config.Config
	exts    []string
	exclude []string
}

func newScanCmd() *cobra.Command {
	opts := &scanOptions{
		cfg: config.Default(),
	}

	cmd := &cobra.Command{
		Use:   "scan",
		Short: "Scan a repository for secrets and APIs",
		RunE: RunWithContext(func(ctx context.Context, _ *cobra.Command, _ []string) error {
			return runScan(ctx, opts)
		}),
	}

	cmd.Flags().StringVar(&opts.cfg.LocalPath, "local", "", "Local directory to scan")
	cmd.Flags().StringVar(&opts.cfg.RepoURL, "repo", "", "Git repository URL")
	cmd.Flags().StringVar(&opts.cfg.OutputFile, "output", "", "Path to save report (e.g. report.md)")
	cmd.Flags().StringVar(&opts.cfg.Format, "format", "markdown", "Output format: markdown or json")
	cmd.Flags().BoolVar(&opts.cfg.History, "history", false, "Scan git commit history")
	cmd.Flags().StringVar(&opts.cfg.SignaturesFile, "signatures", "", "Path to custom signatures JSON file")
	cmd.Flags().StringSliceVar(&opts.exclude, "exclude", nil, "Glob or path patterns to exclude (repeatable)")
	cmd.Flags().StringSliceVar(&opts.exts, "ext", nil, "File extensions to scan (comma-separated or repeatable)")
	cmd.Flags().IntVar(&opts.cfg.Workers, "workers", opts.cfg.Workers, "Number of concurrent worker goroutines")
	cmd.Flags().Float64Var(&opts.cfg.EntropyThreshold, "entropy-threshold", opts.cfg.EntropyThreshold, "Shannon entropy threshold for high-entropy detection")
	cmd.Flags().BoolVar(&opts.cfg.FailOnFindings, "fail-on-findings", false, "Exit with non-zero status if secrets are found")

	return cmd
}

func runScan(ctx context.Context, opts *scanOptions) error {
	cfg := opts.cfg
	if len(opts.exts) > 0 {
		cfg.Extensions = config.ParseExtensions(opts.exts)
	}
	if len(opts.exclude) > 0 {
		cfg.ExcludePatterns = append([]string(nil), opts.exclude...)
	}

	input, err := cfg.Validate()
	if err != nil {
		return err
	}

	if err := output.ValidateFormat(cfg.Format); err != nil {
		return err
	}

	m := metrics.New()
	m.StartScan()

	res, err := engine.Run(ctx, engine.Config{
		Input:      input,
		ScanConfig: cfg,
		Progress:   os.Stderr,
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
	if err := output.SaveReport(res.Findings, res.TargetPath, cfg.OutputFile, cfg.Format, m); err != nil {
		return err
	}
	if cfg.OutputFile != "" {
		fmt.Printf("Report saved to: %s\n", cfg.OutputFile)
	}
	m.EndPhase(metrics.PhaseOutput)

	m.Finish()
	fmt.Println()
	fmt.Println(m.Summary())

	if cfg.FailOnFindings && len(res.Findings) > 0 {
		return FindingsError{Count: len(res.Findings)}
	}
	return nil
}
