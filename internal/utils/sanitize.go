package utils

import (
	"strings"
)

var commonPrefixes = []string{
	"sk-proj-",
	"sk-ant-api03-",
	"sk-",
	"ghp_",
	"gho_",
	"github_pat_",
	"glpat-",
	"xoxb-",
	"xoxp-",
	"xoxa-",
	"xoxr-",
	"xoxs-",
	"eyJ", // JWT prefix
	"AKIA",
	"ASIA",
	"dop_v1_",
	"whsec_",
	"sk_live_",
	"sk_test_",
	"rk_live_",
	"rk_test_",
	"hf_",
	"gsk_",
	"tvly-",
	"xai-",
	"AIza",
	"GOCSPX-",
	"ya29.",
	"PMAK-",
	"----",
}

// SanitizeSecret redacts the middle portion of a secret while preserving
// recognizable provider prefixes when present.
func SanitizeSecret(secret string) string {
	if len(secret) <= 8 {
		return strings.Repeat("*", len(secret))
	}

	keepVisible := 4
	if len(secret) < 10 {
		keepVisible = 2
	}

	if len(secret) <= keepVisible*2 {
		return strings.Repeat("*", len(secret))
	}

	prefix := detectPrefix(secret)
	prefixLen := len(prefix)

	remainingAfterPrefix := len(secret) - prefixLen
	minContent := keepVisible*2 + 3 // visible start + ... + visible end

	if remainingAfterPrefix < minContent {
		return prefix + strings.Repeat("*", 4)
	}

	visibleStart := secret[prefixLen : prefixLen+keepVisible]
	visibleEnd := secret[len(secret)-keepVisible:]

	return prefix + visibleStart + "..." + visibleEnd
}

// detectPrefix identifies common secret prefixes and returns them separately.
func detectPrefix(secret string) string {
	for _, prefix := range commonPrefixes {
		if strings.HasPrefix(secret, prefix) {
			return prefix
		}
	}
	return ""
}
