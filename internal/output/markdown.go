package output

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/Dharshan2208/git-scanner/internal/types"
	"github.com/Dharshan2208/git-scanner/internal/utils"
)

type Finding = types.Finding

// WriteMarkdown writes findings into a markdown report.
// All secrets are automatically sanitized before display (default behavior).
func WriteMarkdown(findings []types.Finding, basePath, outputPath string) (err error) {
	file, err := os.OpenFile(outputPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := file.Close(); err == nil {
			err = cerr
		}
	}()

	fmt.Fprintf(file, "# Git Scanner Report\n\n")
	fmt.Fprintf(file, ">**Note:** Secret values are automatically redacted for security.\n\n")

	if len(findings) == 0 {
		fmt.Fprintln(file, "No secrets found.")
		return nil
	}

	// Group findings by Type
	grouped := make(map[string][]types.Finding)
	for _, f := range findings {
		grouped[f.Type] = append(grouped[f.Type], f)
	}

	// Sort types
	var typesList []string
	for t := range grouped {
		typesList = append(typesList, t)
	}
	sort.Strings(typesList)

	// Write sections
	for _, t := range typesList {
		fmt.Fprintf(file, "## %s\n\n", t)

		for _, f := range grouped[t] {
			relPath, err := filepath.Rel(basePath, f.File)
			if err != nil {
				relPath = f.File // fallback to full path
			}
			// Sanitize secret for safe display
			sanitizedMatch := utils.SanitizeSecret(f.Match)
			fmt.Fprintf(file, "- **File:** `%s`  \n", relPath)
			fmt.Fprintf(file, "  **Line:** %d  \n", f.Line)
			fmt.Fprintf(file, "  **Match:** `%s`\n", sanitizedMatch)
			fmt.Fprintf(file, "  **Commit:** %s  \n", f.Commit)
			fmt.Fprintf(file, "  **Message:** `%s`  \n", f.Message)

			// Lifecycle enrichment (only populated for --history scans).
			if f.IntroducedCommit != "" || f.ExposureWindow != "" {
				if f.IntroducedCommit != "" {
					fmt.Fprintf(file, "  **Introduced:** %s  \n", f.IntroducedCommit)
				}
				if f.RemovedCommit != "" {
					fmt.Fprintf(file, "  **Removed:** %s  \n", f.RemovedCommit)
				} else if f.StillPresentInHEAD {
					fmt.Fprintf(file, "  **Removed:** (still present in HEAD)  \n")
				}
				if f.ExposureWindow != "" {
					fmt.Fprintf(file, "  **Exposure:** %s  \n", f.ExposureWindow)
				} else if f.ExposureCommits > 0 {
					fmt.Fprintf(file, "  **Exposure:** Exposed for %d commits  \n", f.ExposureCommits)
				}
			}

			// Blank line between findings for readability.
			fmt.Fprintln(file)
		}

		fmt.Fprintf(file, "---\n")
	}

	fmt.Fprintf(file, "**Total unique findings:** %d\n", len(findings))

	return nil
}
