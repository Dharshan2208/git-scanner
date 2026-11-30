# git-scanner

A fast, concurrent Go CLI for detecting leaked API keys, credentials, and high-entropy secrets across working trees and full Git commit histories.

[![CI](https://github.com/Dharshan2208/git-scanner/actions/workflows/ci.yml/badge.svg)](https://github.com/Dharshan2208/git-scanner/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/github/go-mod/go-version/Dharshan2208/git-scanner)](go.mod)
[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL_3.0-blue.svg)](LICENSE)

## Demo

> **Screenshot / Demo Placeholder**: Replace with a terminal recording (`asciinema` or VHS GIF) showing a `--history` scan and summary output.

```text
$ git-scanner scan --local . --output report.md
Resolved Path :  .
[FOUND] .env | Anthropic API Key | Line : 4
       Match: sk-ant-api03-XXXX...XXXX
Scanning completed.....
Total findings : 1
Report saved to: report.md

────────────────────────────────────────────────────────
  SCAN SUMMARY
────────────────────────────────────────────────────────
  Wall time       : 21.4ms
  Throughput      : 514 files/s
  Files
    Discovered : 11
    Scanned    : 11
    Skipped    : 4
  Findings        : 1
    ├─ Anthropic API Key   : 1
────────────────────────────────────────────────────────
```

## Features

- **Multi-strategy detection**:
  - **48 embedded regex signatures** (`internal/detector/sign.json`) for AWS, OpenAI, Anthropic, GitHub, Stripe, Slack, Discord, Supabase, database URIs, and more.
  - **Two-tier keyword heuristics** (`internal/detector/keyword.go`) distinguishing high-confidence credential keys (`api_key`, `aws_secret_access_key`) from generic keys (`token`, `secret`).
  - **Shannon entropy analysis** (`internal/detector/entropy.go`) for unknown high-randomness tokens (`>= 30` chars, entropy `> 5.0`).
- **Local, remote, and full-history scanning**: Scan a local directory (`--local`), shallow-clone and scan a remote HTTP/HTTPS/SSH repo in `os.TempDir()` (`--repo`), or inspect every commit tree in Git history (`--history`) without checking out commits to disk.
- **Lifecycle exposure tracking**: Tracks when each secret was introduced, removed (including commits with zero remaining findings), total exposed commits, and whether it is still present in `HEAD`.
- **Concurrent execution**: `runtime.NumCPU()` worker pool for working-tree files and parallel commit scanning in history mode, with graceful `SIGINT`/`SIGTERM` cancellation.
- **Secret redaction & structured reports**: Console, Markdown, and JSON outputs redact matched secrets while preserving recognizable prefixes, and save report files with `0600` permissions.

## Architecture

```mermaid
flowchart TD
    CLI["CLI (cmd/scan.go)"] --> Engine["Scan Orchestrator (internal/engine)"]
    Engine --> Resolve["Repo Resolver (internal/repo)"]
    Resolve -->|--local / --repo| Mode{Scan Mode}
    Mode -->|Working Tree| Walker["FS Walker (internal/walker)"]
    Walker --> Pool["Worker Pool (internal/worker)"]
    Pool --> Scanner["Line Scanner (internal/scanner)"]
    Mode -->|--history| History["Parallel Commit Walker (internal/git)"]
    History --> TreeWalker["Git Tree Collector (internal/walker)"]
    TreeWalker --> Scanner
    Scanner --> Detectors["Detectors: Engine / Keyword / Entropy (internal/detector)"]
    Detectors --> Agg["Aggregator & Dedup (internal/aggregator)"]
    Detectors --> Lifecycle["Lifecycle State Machine (internal/lifecycle)"]
    Agg --> Output["Reporters: Console / Markdown / JSON (internal/output)"]
    Lifecycle --> Output
    Metrics["ScanMetrics (internal/metrics)"] -.-> Engine
    Metrics -.-> Pool
    Metrics -.-> Output
```

## Tech Stack

- **Language**: Go (`1.25.0+` in [`go.mod`](go.mod))
- **CLI Framework**: [`github.com/spf13/cobra`](https://github.com/spf13/cobra) `v1.10.2`
- **Git Engine**: [`github.com/go-git/go-git/v5`](https://github.com/go-git/go-git/v5) `v5.17.2`
- **Signatures**: Embedded JSON via Go `//go:embed` (`internal/detector/sign.json`)

## Prerequisites

- **Go**: `1.25.0` or newer
- **Git** *(optional)*: Required only for running external OSS repository checks (`TestRealRepo_MediumOSS`)

## Installation & Running

### Build from source

```bash
git clone https://github.com/Dharshan2208/git-scanner.git
cd git-scanner
make build
./git-scanner scan --local .
```

### Install via `go install`

```bash
go install github.com/Dharshan2208/git-scanner@latest
git-scanner scan --local /path/to/repo
```

### Run without building

```bash
go run . scan --local .
```

## Configuration & Environment Variables

`git-scanner` configures behavior via CLI flags (no custom runtime environment variables are read by the binary itself):

| Flag / Env Var | Default | Description |
| :--- | :--- | :--- |
| `--local <path>` | `""` | Local directory to scan (mutually exclusive with `--repo`). |
| `--repo <url>` | `""` | Remote Git URL (`https://`, `http://`, `git@`, `ssh://`) cloned into `os.TempDir()` and cleaned up after scan. |
| `--output <file>` | `""` | File path to save a report (`0600` permissions; console only when omitted). |
| `--format <fmt>` | `markdown` | Report format when `--output` is set: `markdown` (`md`) or `json`. |
| `--history` | `false` | Scan Git commit diffs in topological order and attach lifecycle metadata (disables shallow clone for `--repo`). |
| `--signatures <file>` | `""` | Path to a custom signatures JSON file overriding embedded rules. |
| `--exclude <pattern>` | `[]` | Glob or path pattern to exclude (repeatable; combined with `.gitscannerignore`). |
| `--ext <list>` | *(defaults)* | File extensions to scan (comma-separated or repeatable, e.g. `.go,.py,.tf`). |
| `--workers <n>` | `NumCPU` | Number of concurrent worker goroutines. |
| `--entropy-threshold <f>` | `5.0` | Shannon entropy cutoff (`0`–`8`) for high-entropy detection. |
| `--fail-on-findings` | `false` | Exit with non-zero status when any secrets are detected (useful in CI). |
| `SSH_AUTH_SOCK` *(env)* | *(system)* | Used implicitly by `go-git` / `ssh-agent` when cloning private `git@`/`ssh://` repositories. |

## Usage Examples

```bash
# Scan the current directory and print redacted findings to stdout
./git-scanner scan --local .

# Clone and scan a remote repository, saving a Markdown report
./git-scanner scan --repo https://github.com/OWNER/REPO --output report.md

# Scan full Git commit history and export JSON with scan metrics
./git-scanner scan --local /path/to/repo --history --output report.json --format json
```

### Default Scanning Scope

- **Included extensions**: `.go`, `.js`, `.jsx`, `.ts`, `.tsx`, `.py`, `.rb`, `.php`, `.java`, `.rs`, `.c`, `.sh`, `.bash`, `.zsh`, `.ps1`, `.env`, `.json`, `.yaml`, `.yml`, `.toml`, `.ini`, `.cfg`, `.conf`, `.properties`, `.xml`, `.sql`, `.tf`, `.tfvars`, `.pem`, `.key`, `.txt` (overridable via `--ext`)
- **Skipped directories**: `.git`, `node_modules`, `vendor`, `dist`, `build`, `temp`, `.venv`, `venv`, `__pycache__`, `target`, `.next`
- **Skipped filenames**: `package-lock.json`, `yarn.lock`, `pnpm-lock.yaml`, `go.sum`, `composer.lock`, `.DS_Store`
- **Custom ignores**: Patterns from `.gitscannerignore` (if present in target root) and `--exclude`
- **Size caps**: Files larger than `500 KB` are skipped in `--history` mode; single lines above `1 MB` return `bufio.ErrTooLong`.

## Project Structure

```text
.
├── .github/
│   ├── ISSUE_TEMPLATE/      # Bug report and feature request templates
│   ├── PULL_REQUEST_TEMPLATE.md
│   └── workflows/           # GitHub Actions CI workflow
├── cmd/                     # Cobra CLI root and scan command
├── internal/
│   ├── aggregator/          # Finding deduplication and sorting
│   ├── config/              # CLI/scan configuration and .gitscannerignore matching
│   ├── detector/            # Embedded sign.json, Engine loader, keyword & entropy detectors
│   ├── engine/              # Unified scan pipeline orchestrator
│   ├── git/                 # Topological commit ordering and parent-diff traversal via go-git
│   ├── lifecycle/           # Streaming diff scanner and exposure state machine
│   ├── metrics/             # Thread-safe phase timings, counters, and summary formatter
│   ├── output/              # Console, Markdown, and JSON reporters
│   ├── repo/                # Local path validation and context-aware remote cloning
│   ├── scanner/             # Buffered line/stream scanner with pooled buffers
│   ├── types/               # Shared Finding struct
│   ├── utils/               # Secret redaction and hash truncation helpers
│   ├── walker/              # Filesystem and git-tree file filters
│   └── worker/              # Concurrent file scanning worker pool
├── tests/
│   └── benchmark_test.go    # Synthetic pipeline tests, leak check, OSS benchmarks
├── .env.example
├── .pre-commit-config.yaml
├── CHANGELOG.md
├── CONTRIBUTING.md
├── Dockerfile
├── LICENSE                  # GNU AGPL-3.0
├── Makefile
├── README.md
├── go.mod
├── go.sum
└── main.go                  # Entry point and signal-handling context
```

## Testing

Run the offline unit, integration, and race-detector test suite (`make test`):

```bash
go test -race -short ./...
```

Run all tests including external OSS repository checks (requires internet access and `git`):

```bash
go test -race ./...
```

Run benchmarks:

```bash
make bench
```

## Roadmap

- [ ] Emit SARIF output format for GitHub Code Scanning integration.
- [ ] Add multi-parent merge diff edge-case handling and branch-scoped `HEAD` lifecycle filtering.
- [ ] Support config file (`git-scanner.yaml`) loading alongside CLI flags.

## Contributing

Contributions are welcome! See [CONTRIBUTING.md](CONTRIBUTING.md) for development setup, commit guidelines, and signature testing rules.

## License

Licensed under the [GNU Affero General Public License v3.0 (AGPL-3.0)](LICENSE).
