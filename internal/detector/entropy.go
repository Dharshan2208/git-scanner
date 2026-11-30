package detector

import (
	"math"
	"regexp"
	"strings"
)

// Match long tokens (possible secrets).
var tokenRegex = regexp.MustCompile(`[A-Za-z0-9+/=_-]{30,}`)

// calculateEntropy computes Shannon entropy of a string without heap allocations.
func calculateEntropy(s string) float64 {
	if len(s) == 0 {
		return 0
	}

	var freq [256]int
	for i := 0; i < len(s); i++ {
		freq[s[i]]++
	}

	var entropy float64
	length := float64(len(s))

	for _, count := range freq {
		if count == 0 {
			continue
		}
		p := float64(count) / length
		entropy -= p * math.Log2(p)
	}

	return entropy
}

// DefaultEntropyThreshold is the Shannon entropy cutoff used by FindHighEntropy.
const DefaultEntropyThreshold = 5.0

// FindHighEntropy detects suspicious high-entropy tokens using DefaultEntropyThreshold.
func FindHighEntropy(line string) []string {
	return FindHighEntropyWithThreshold(line, DefaultEntropyThreshold)
}

// FindHighEntropyWithThreshold detects suspicious tokens whose Shannon entropy exceeds threshold.
func FindHighEntropyWithThreshold(line string, threshold float64) []string {
	if len(line) < 30 {
		return nil
	}

	if threshold <= 0 {
		threshold = DefaultEntropyThreshold
	}

	tokens := tokenRegex.FindAllString(line, -1)
	if len(tokens) == 0 {
		return nil
	}

	var results []string
	for _, token := range tokens {
		if len(token) < 30 || isLikelyFalsePositive(token) {
			continue
		}

		if calculateEntropy(token) > threshold {
			results = append(results, token)
		}
	}

	return results
}

// isLikelyFalsePositive reduces noise from hashes, encoded headers, and repeated runs.
func isLikelyFalsePositive(token string) bool {
	lower := strings.ToLower(token)

	if strings.Contains(lower, "sha256") ||
		strings.Contains(lower, "md5") ||
		strings.Contains(lower, "base64") ||
		strings.Contains(lower, "-----begin") ||
		strings.Contains(lower, "-----end") ||
		strings.HasPrefix(lower, "eyj") {
		return true
	}

	return hasTooManyRepeats(token)
}

// hasTooManyRepeats skips strings with long runs of the same character.
func hasTooManyRepeats(s string) bool {
	count := 1
	maxRepeat := 1
	for i := 1; i < len(s); i++ {
		if s[i] == s[i-1] {
			count++
			if count > maxRepeat {
				maxRepeat = count
			}
		} else {
			count = 1
		}
	}
	return maxRepeat > 6
}
