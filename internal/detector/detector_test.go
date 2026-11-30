package detector

import (
	"math"
	"strings"
	"testing"
)

func TestNewEngine_AllSignatures(t *testing.T) {
	eng, err := NewEngine()
	if err != nil {
		t.Fatalf("NewEngine failed: %v", err)
	}
	if len(eng.Signatures) != 48 {
		t.Fatalf("expected 48 signatures, got %d", len(eng.Signatures))
	}

	samples := map[string]string{
		"OpenAI API Key (Legacy)":          "sk-" + strings.Repeat("a", 48),
		"OpenAI API Key (Project)":         "sk-proj-" + strings.Repeat("a", 48),
		"Anthropic API Key":                "sk-ant-api03-" + strings.Repeat("a", 60),
		"Tavily API Key":                   "tvly-" + strings.Repeat("a", 24),
		"Google API/GCP Key":               "AIza" + strings.Repeat("A", 35),
		"OpenRouter API Key":               "sk-or-v1-" + strings.Repeat("a", 64),
		"xAI (Grok) API Key":               "xai-" + strings.Repeat("a", 60),
		"Groq API Key":                     "gsk_" + strings.Repeat("a", 32),
		"HuggingFace Token":                "hf_" + strings.Repeat("a", 34),
		"AWS Access Key ID":                "AKIA" + strings.Repeat("A", 16),
		"AWS Session Token":                "ASIA" + strings.Repeat("A", 16),
		"DigitalOcean PAT":                 "dop_v1_" + strings.Repeat("a", 64),
		"GitHub Classic PAT":               "ghp_" + strings.Repeat("a", 36),
		"GitHub Fine-Grained PAT":          "github_pat_" + strings.Repeat("a", 22) + "_" + strings.Repeat("b", 59),
		"GitLab PAT":                       "glpat-" + strings.Repeat("a", 20),
		"NPM Access Token":                 "npm_" + strings.Repeat("a", 36),
		"PyPI Upload Token":                "pypi-AgEIcHlwaS5vcmc" + strings.Repeat("a", 50),
		"Postman API Key":                  "PMAK-" + strings.Repeat("a", 24) + "-" + strings.Repeat("b", 34),
		"Discord Bot Token":                "M" + strings.Repeat("a", 24) + ".abcdef." + strings.Repeat("b", 27),
		"Discord Webhook":                  "https://discord.com/api/webhooks/123456789012345678/" + strings.Repeat("a", 64),
		"Slack Bot Token":                  "xoxb-1234567890-1234567890123-" + strings.Repeat("a", 24),
		"Slack User Token":                 "xoxp-1234567890-" + strings.Repeat("a", 24),
		"Slack Webhook":                    "https://hooks.slack.com/services/T12345678/B12345678/" + strings.Repeat("a", 24),
		"Telegram Bot Token":               "123456789:" + strings.Repeat("a", 35),
		"Twilio API Key":                   "SK" + strings.Repeat("a", 32),
		"Stripe Secret Key":                "sk_live_" + strings.Repeat("a", 24),
		"Supabase PAT":                     "sbp_" + strings.Repeat("a", 40),
		"Firebase Server Key":              "AAAA1234567:" + strings.Repeat("a", 140),
		"Airtable PAT":                     "pat" + strings.Repeat("a", 14) + "." + strings.Repeat("b", 64),
		"Appwrite API Key":                 `appwrite_api_key = "` + strings.Repeat("a", 32) + `"`,
		"AWS Secret Access Key (Env Var)":  `aws_secret_access_key = "` + strings.Repeat("A", 40) + `"`,
		"Stripe Webhook Secret":            "whsec_" + strings.Repeat("a", 32),
		"Slack App Token":                  "xapp-" + strings.Repeat("a", 24),
		"Google OAuth Client Secret":       "GOCSPX-" + strings.Repeat("a", 20),
		"Google OAuth Access Token":        "ya29." + strings.Repeat("a", 24),
		"Twilio Auth Token (Context)":      `twilio_auth_token = "` + strings.Repeat("a", 32) + `"`,
		"Azure Storage Connection String":  "DefaultEndpointsProtocol=https;AccountName=acct;AccountKey=" + strings.Repeat("A", 44) + ";EndpointSuffix=core.windows.net",
		"MongoDB Connection URI":           "mongodb+srv://user:pass@cluster.mongodb.net/db",
		"PostgreSQL Connection URI":        "postgresql://user:pass@localhost:5432/db",
		"MySQL/MariaDB Connection URI":     "mysql://user:pass@localhost:3306/db",
		"Redis Connection URI (Password)":  "redis://:pass@localhost:6379",
		"RabbitMQ/AMQP URI":                "amqps://user:pass@rabbit.internal:5671/vhost",
		"Confluent Cloud Bootstrap Server": "bootstrap.servers=pkc-12345.confluent.cloud:9092",
		"Confluent Cloud API Key":          "sasl.username=ABCDEF1234567890",
		"Confluent Cloud API Secret":       "sasl.password=" + strings.Repeat("A", 44),
		"Supabase JWT Key":                 `supabase_anon_key = "eyJhbGciOiJIUzI1NiJ9.eyJyb2xlIjoiYW5vbiJ9.sig12345"`,
		"Supabase Key (Generic)":           `supabase_key = "` + strings.Repeat("a", 24) + `"`,
		"Supabase Password":                `supabase_password = "StrongPass123!"`,
	}

	seen := make(map[string]bool, len(eng.Signatures))
	for _, sig := range eng.Signatures {
		if seen[sig.Name] {
			t.Errorf("duplicate signature name %q", sig.Name)
		}
		seen[sig.Name] = true

		sample, ok := samples[sig.Name]
		if !ok {
			t.Errorf("missing test sample for signature %q", sig.Name)
			continue
		}
		if !sig.Regex.MatchString(sample) {
			t.Errorf("signature %q failed to match sample %q", sig.Name, sample)
		}
		if sig.Regex.MatchString("plain benign line without secrets") {
			t.Errorf("signature %q unexpectedly matched benign text", sig.Name)
		}
	}
}

func TestFindKeywordBased(t *testing.T) {
	tests := []struct {
		name      string
		line      string
		wantCount int
		wantFirst string
	}{
		{
			name:      "no assignment separator skips fast",
			line:      "const api_key secret_key password",
			wantCount: 0,
		},
		{
			name:      "multi-word keyword matches quoted secret",
			line:      `api_key = "abc123def456"`,
			wantCount: 1,
			wantFirst: "abc123def456",
		},
		{
			name:      "generic keyword matches valid value",
			line:      `token: "tok987654321a"`,
			wantCount: 1,
			wantFirst: "tok987654321a",
		},
		{
			name:      "rejects placeholder values",
			line:      `password = "CHANGEME1234" secret_key = "XXXX12345678"`,
			wantCount: 0,
		},
		{
			name:      "rejects values lacking letters or digits",
			line:      `password = "onlylettersvalue" api_key = "123456789012"`,
			wantCount: 0,
		},
		{
			name:      "deduplicates identical matches across tiers",
			line:      `api_key = "sec12345678" key = "sec12345678"`,
			wantCount: 1,
			wantFirst: "sec12345678",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := FindKeywordBased(tc.line)
			if len(got) != tc.wantCount {
				t.Fatalf("got %d matches (%v), want %d", len(got), got, tc.wantCount)
			}
			if tc.wantCount > 0 && got[0] != tc.wantFirst {
				t.Errorf("got[0] = %q, want %q", got[0], tc.wantFirst)
			}
		})
	}
}

func TestFindHighEntropy_AndCalculateEntropy(t *testing.T) {
	if got := calculateEntropy(""); got != 0 {
		t.Errorf("calculateEntropy(\"\") = %v, want 0", got)
	}
	if got := calculateEntropy("aaaa"); math.Abs(got) > 1e-9 {
		t.Errorf("calculateEntropy(\"aaaa\") = %v, want 0", got)
	}
	if got := calculateEntropy("ab"); math.Abs(got-1.0) > 1e-9 {
		t.Errorf("calculateEntropy(\"ab\") = %v, want 1.0", got)
	}

	highEntropyToken := "aB3dE5gH7jK9mN1pQ3rS5tU7vW9xY1zA2cD4eF6gH8"
	tests := []struct {
		name      string
		line      string
		wantCount int
	}{
		{name: "short line ignored", line: "short_key_123", wantCount: 0},
		{name: "repeated characters filtered", line: strings.Repeat("A", 40), wantCount: 0},
		{name: "jwt prefix filtered", line: "eyJ" + highEntropyToken, wantCount: 0},
		{name: "sha256 label filtered", line: "sha256_" + highEntropyToken, wantCount: 0},
		{name: "high entropy token detected", line: `const s = "` + highEntropyToken + `"`, wantCount: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := FindHighEntropy(tc.line)
			if len(got) != tc.wantCount {
				t.Fatalf("got %v (len %d), want %d", got, len(got), tc.wantCount)
			}
		})
	}

	if got := FindHighEntropyWithThreshold(`const s = "`+highEntropyToken+`"`, 7.9); len(got) != 0 {
		t.Errorf("expected 0 matches at threshold 7.9, got %v", got)
	}
}
