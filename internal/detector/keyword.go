package detector

import (
	"regexp"
	"strings"
)

var multiWordKeywords = []string{
	"aws_secret_access_key",
	"aws_access_key_id",
	"client_secret", "clientsecret",
	"access_token", "accesstoken",
	"private_key", "privatekey",
	"secret_key", "secretkey", "secret-key",
	"auth_token",
	"api_key", "apikey", "api-key",
	"passwd", "pwd",
}

var genericKeywords = []string{
	"authorization",
	"credentials", "credential",
	"password",
	"secret",
	"bearer",
	"token",
	"auth",
	"key",
}

var (
	multiWordRegex      = buildKeywordRegex(multiWordKeywords)
	genericKeywordRegex = buildKeywordRegex(genericKeywords)
)

func buildKeywordRegex(keywords []string) *regexp.Regexp {
	escaped := make([]string, len(keywords))
	for i, kw := range keywords {
		escaped[i] = regexp.QuoteMeta(kw)
	}
	pattern := `(?i)\b(?:` + strings.Join(escaped, "|") + `)\b\s*[:=]\s*["']?([A-Za-z0-9+/=_\-.@:]{8,})["']?`
	return regexp.MustCompile(pattern)
}

// FindKeywordBased detects secrets using a two-tier keyword heuristic:
// 1. Multi-word credential identifiers (e.g. api_key, secret_key)
// 2. Generic credential identifiers (e.g. token, password)
func FindKeywordBased(line string) []string {
	if !strings.ContainsAny(line, ":=") {
		return nil
	}

	var results []string
	results = appendKeywordMatches(results, multiWordRegex, line)
	results = appendKeywordMatches(results, genericKeywordRegex, line)

	if len(results) <= 1 {
		return results
	}
	return deduplicate(results)
}

func appendKeywordMatches(dst []string, re *regexp.Regexp, line string) []string {
	for _, match := range re.FindAllStringSubmatchIndex(line, -1) {
		if len(match) < 4 {
			continue
		}
		value := strings.Trim(line[match[2]:match[3]], `"' `)
		if isValidSecretValue(value) {
			dst = append(dst, value)
		}
	}
	return dst
}

func isValidSecretValue(value string) bool {
	if len(value) < 8 {
		return false
	}

	upperValue := strings.ToUpper(value)
	if strings.Contains(upperValue, "XXXX") ||
		strings.Contains(upperValue, "CHANGEME") ||
		strings.Contains(upperValue, "YOUR_") ||
		strings.Contains(upperValue, "EXAMPLE") ||
		strings.Contains(upperValue, "TEST") ||
		strings.Contains(upperValue, "PLACEHOLDER") {
		return false
	}

	hasLetter := false
	hasNumber := false
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			hasLetter = true
		} else if c >= '0' && c <= '9' {
			hasNumber = true
		}
		if hasLetter && hasNumber {
			return true
		}
	}

	return false
}

func deduplicate(results []string) []string {
	seen := make(map[string]struct{}, len(results))
	unique := make([]string, 0, len(results))
	for _, v := range results {
		if _, ok := seen[v]; !ok {
			seen[v] = struct{}{}
			unique = append(unique, v)
		}
	}
	return unique
}
