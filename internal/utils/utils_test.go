package utils

import (
	"testing"
)

func TestSanitizeSecret(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "short <= 8", in: "12345678", want: "********"},
		{name: "length 9 keeps 2 each end? no <=8 masked, 9 keeps prefix/stars", in: "123456789", want: "12...89"},
		{name: "github prefix preserved", in: "ghp_1234567890abcdef1234567890abcdef1234", want: "ghp_1234...1234"},
		{name: "openai project prefix preserved", in: "sk-proj-abcd1234567890wxyz", want: "sk-proj-abcd...wxyz"},
		{name: "aws prefix preserved", in: "AKIAIOSFODNN7EXAMPLE", want: "AKIAIOSF...MPLE"},
		{name: "jwt prefix preserved", in: "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9", want: "eyJhbGc...VCJ9"},
		{name: "generic long secret", in: "supersecretvalue1234", want: "supe...1234"},
		{name: "short after prefix", in: "sk-proj-abc123", want: "sk-proj-****"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := SanitizeSecret(tc.in); got != tc.want {
				t.Errorf("SanitizeSecret(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestShortHash(t *testing.T) {
	if got := ShortHash("abcdef123456", 8); got != "abcdef12" {
		t.Errorf("ShortHash = %q, want abcdef12", got)
	}
	if got := ShortHash("abc", 8); got != "abc" {
		t.Errorf("ShortHash short = %q, want abc", got)
	}
}
