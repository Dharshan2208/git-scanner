# Contributing to `git-scanner`

Thank you for contributing to `git-scanner`!

## Development Setup

- Go `1.25.0` or newer (see [`go.mod`](go.mod))
- `make` and `golangci-lint` (optional, used for local verification)

Clone the repository and verify the local build and test suite:

```bash
git clone https://github.com/Dharshan2208/git-scanner.git
cd git-scanner
go test -race -short ./...
```

## Workflow

1. Fork the repository and create a branch from `main` (e.g. `fix/entropy-false-positive` or `feat/custom-ignore`).
2. Keep changes focused and small; include unit tests covering both happy paths and failure/cancellation cases.
3. Follow Conventional Commits (`feat:`, `fix:`, `refactor:`, `test:`, `docs:`, `chore:`) with imperative subjects under 72 characters.
4. Run formatting, vet, build, and race-enabled tests before opening a pull request:

```bash
gofmt -w .
go vet ./...
go test -race -short ./...
go build ./...
```

## Adding or Updating Secret Signatures

When modifying [`internal/detector/sign.json`](internal/detector/sign.json):

- Avoid broad URL or non-secret configuration patterns that cause false positives.
- Add both a positive sample and a benign negative check in [`internal/detector/detector_test.go`](internal/detector/detector_test.go).
- If the regex uses a capture group for the secret value, keep the secret in the final capture group so [`internal/scanner/scanner.go`](internal/scanner/scanner.go) extracts only the secret token.
