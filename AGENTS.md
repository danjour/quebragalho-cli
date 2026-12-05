# Repository Guidelines for QG

These instructions apply to all work in this repository. For the user-facing
guide to extending QG with specialists, hooks, plugins, MCP, and skills, see
[docs/EXTENDING.md](docs/EXTENDING.md).

## 1. Contribution and Pull Request Rules

- Before opening any pull request, read and follow [CONTRIBUTING.md](CONTRIBUTING.md).
  Parent-issue, approval-label, and scope rules live there.
- Keep each change focused on the approved scope; no unrelated fixes, refactors, formatting, generated output, or local changes.
- Discuss new languages, runtimes, major dependency changes, and broad
  rewrites with maintainers before implementation.
- Describe what/why, link the parent issue, list validation; screenshots for UI changes.

## 2. Implementation Conventions

- Use the Go version from `go.mod` (enforced by Make/CI); build and release
  only via `make` and `go run ./cmd/qg-release ...`.
- Keep tests beside their source (`foo_test.go` plus a regression test); run
  concurrent code under `-race`.
- Prefer one cross-platform function with small `GOOS` checks over duplicated
  helpers. Preserve the user's working tree; never stage or commit unrelated files.

## 3. Required Validation

From the repo root, before commit, PR, or task completion:

`make lint test lint-static vulncheck diff-check` + `go run ./cmd/qg-release build` + `go run ./cmd/qg-release smoke`
`make lint` = `fmt-check`+`vet`, `make test` = race suite, `make lint-static` blocks in CI. Fix failures; report exact ones the environment blocks.

## 4. Common Review Blockers

Fix before review:

- **Fresh base:** rebase onto the PR base; a stale head rolling back mainline is a hard blocker.
- **Platform truth:** pass on Linux/macOS/Windows; compare paths canonicalized, never raw `t.TempDir()`.
- **Targets:** only [CONTRIBUTING.md](CONTRIBUTING.md#supported-platforms) targets count; `plan9` is fixture-only.
- **Security:** secrets out of argv/env/logs (redact both paths); fail closed; contain at open/use (rooted/handle-relative, no-follow on every component — final-only fails, reparse points too on Windows); roll back only what you created; never report success on failed cleanup.
- **Normalize before matching:** canonicalize first, then match; include a split case in the test.
- **Atomic state:** temp file + atomic replace (create-exclusive or a write lock alone is not enough for readers); serialize read-modify-write.
- **Tests match the claim:** regression incl. failure path; non-Linux case for path logic.
- **Honest scope:** description/help/comments match what shipped; no allowlist widening by name.
- **Tool floors:** record the exact-subcommand floor (git `--end-of-options`: general parser 2.24 but `rev-parse` 2.30; `--show-current` branch 2.22) or keep a fallback; skip below it.
- **Fail-before proof:** each regression test must fail unfixed, for the reason claimed; call the target layer directly.
- **Hermetic tests:** never touch real config/cache; redirect XDG + `HOME` (+ `%AppData%`/`%LocalAppData%`) or take the dir as a parameter.
- **Error codes:** confirm per target/flag combo; never reason from the man page.
