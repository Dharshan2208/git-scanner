package detector

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
)

//go:embed sign.json
var signatureFS embed.FS

type rawSignature struct {
	Name    string `json:"name"`
	Pattern string `json:"pattern"`
}

// Signature pairs a human-readable rule name with its compiled regular expression.
type Signature struct {
	Name  string
	Regex *regexp.Regexp
}

// Engine holds compiled detection signatures loaded from embedded or custom configuration.
type Engine struct {
	Signatures []Signature
}

// NewEngine loads and compiles the embedded secret signatures.
func NewEngine() (*Engine, error) {
	data, err := signatureFS.ReadFile("sign.json")
	if err != nil {
		return nil, fmt.Errorf("read embedded signatures: %w", err)
	}
	return compileSignatures(data)
}

// NewEngineFromFile loads and compiles secret signatures from a JSON file on disk.
func NewEngineFromFile(path string) (*Engine, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read signatures file %q: %w", path, err)
	}
	return compileSignatures(data)
}

func compileSignatures(data []byte) (*Engine, error) {
	var config struct {
		Signatures []rawSignature `json:"signatures"`
	}

	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("parse signatures JSON: %w", err)
	}

	sigs := make([]Signature, 0, len(config.Signatures))
	for _, sig := range config.Signatures {
		re, err := regexp.Compile(sig.Pattern)
		if err != nil {
			return nil, fmt.Errorf("compile signature %q: %w", sig.Name, err)
		}
		sigs = append(sigs, Signature{
			Name:  sig.Name,
			Regex: re,
		})
	}

	return &Engine{Signatures: sigs}, nil
}
