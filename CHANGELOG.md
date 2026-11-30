# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- Configuration support via `internal/config` and CLI flags: `--signatures`, `--exclude`, `--ext`, `--workers`, `--entropy-threshold`, `--fail-on-findings`, and `.gitscannerignore` files.
- Expanded default scanned file extensions (`.tf`, `.tfvars`, `.sh`, `.toml`, `.rs`, `.java`, `.rb`, `.pem`, `.key`, etc.).
- Streaming parent-diff Git history scanning (`git.ScanHistoryDiffs`) with topological commit ordering and `Scanner.ScanReader`.
- GitHub Actions CI workflow, `.golangci.yml`, `Makefile`, `Dockerfile`, `.dockerignore`, `.pre-commit-config.yaml`, `CONTRIBUTING.md`, `.env.example`, and issue/PR templates.
- Unit test suite covering `cmd`, `aggregator`, `config`, `detector`, `engine`, `git`, `lifecycle`, `metrics`, `output`, `repo`, `scanner`, `utils`, `walker`, and `worker`.

### Changed
- Extracted unified scan pipeline orchestration into `internal/engine.Run` and replaced global signature slices with `*detector.Engine`.
- Updated `repo.Resolve` to clone into `os.TempDir()` using `git.PlainCloneContext` with shallow (`Depth: 1`) clones when `--history` is disabled.
- Optimized hot-path detection by combining 26 keyword regexes into 2 alternation regexes, using stack-allocated `[256]int` entropy frequency arrays, and pooling `bufio.Scanner` buffers.
- Enforced `0600` file permissions on saved Markdown and JSON reports and populated `repository` metadata in JSON output.

### Fixed
- Extracted exact matched secrets (or capture groups) in `internal/scanner` instead of storing entire lines.
- Fixed context cancellation deadlocks in `worker` and premature channel closure in `walker`.
- Fixed lifecycle tracking so secrets removed in clean commits are marked as removed instead of `still present in HEAD`.
- Fixed `PhaseWalk`, `BytesScanned`, and cancellation metrics accounting.
- Removed non-secret URL/configuration signatures and overlapping Supabase JWT duplicates from `internal/detector/sign.json`.
