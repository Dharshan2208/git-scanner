package output

import (
	"fmt"
	"io"
	"path/filepath"

	"github.com/Dharshan2208/git-scanner/internal/types"
	"github.com/Dharshan2208/git-scanner/internal/utils"
)

// PrintFindings writes sanitized findings to w.
func PrintFindings(w io.Writer, findings []types.Finding, basePath string) {
	for _, f := range findings {
		relPath, err := filepath.Rel(basePath, f.File)
		if err != nil {
			relPath = f.File
		}
		sanitizedMatch := utils.SanitizeSecret(f.Match)
		fmt.Fprintf(w, "[FOUND] %s | %s | Line : %d\n", relPath, f.Type, f.Line)
		fmt.Fprintf(w, "       Match: %s\n", sanitizedMatch)
		if f.Commit != "" {
			short := utils.ShortHash(f.Commit, 8)
			fmt.Fprintf(w, "       Commit: %s | %s\n", short, f.Message)
		}
	}

	fmt.Fprintf(w, "Scanning completed.....\n")
	fmt.Fprintf(w, "Total findings : %d\n", len(findings))
}
