# QG build/test/lint targets. AGENTS.md says to build and run quality checks
# with `make` — these targets back those instructions.
.DEFAULT_GOAL := build
GO_VERSION = $(word 2,$(shell git grep -G -h "^go[[:space:]]" -- go.mod))
GO_TOOLCHAIN = go$(GO_VERSION)
DEADCODE_VERSION := v0.46.0
GOLANGCI_LINT_VERSION := v2.12.2
GOVULNCHECK_VERSION := v1.3.0

.PHONY: build release test vet fmt fmt-check lint lint-static deadcode vulncheck vulncheck-windows diff-check help

# Build the main CLI binary into ./qg plus its real on-disk alias ./quebragalho
# (same bytes; the CLI is argv0-agnostic, so the alias needs no wrapper).
build:
	go build -o qg ./cmd/qg
	cp qg quebragalho

# Package release archives for every supported desktop/server target with
# SHA-256 checksums, then verify them all. Cross targets skip the executable
# smoke (they cannot run here); `qg-release verify` checks every archive digest.
release:
	rm -rf dist/release
	go run ./cmd/qg-release package --goos darwin --goarch arm64 --allow-cross
	go run ./cmd/qg-release package --goos darwin --goarch amd64 --allow-cross
	go run ./cmd/qg-release package --goos linux  --goarch amd64 --allow-cross
	go run ./cmd/qg-release package --goos linux  --goarch arm64 --allow-cross
	go run ./cmd/qg-release package --goos windows --goarch amd64 --allow-cross
	go run ./cmd/qg-release package --goos windows --goarch arm64 --allow-cross
	go run ./cmd/qg-release verify

# Run the full test suite with the race detector (matches CI expectations).
# The tui package is wall-clock-bound: hundreds of acceptance scenarios drive
# real subprocesses through real-time waits, and -race slows rendering
# further. Measured 411s on a 4-core EPYC; the 10m default go test timeout
# would panic on ~2.6x slower runners (Contabo-class dev boxes, and the
# ubuntu-latest CI runner is slower than fast dev machines too). 25m is ~3.5x
# the reference measurement: finite enough to fail a true hang, with margin
# for slow machines. Keep it below the CI race job's 30m ceiling.
test:
	go test ./... -race -count=1 -timeout 25m

vet:
	go vet ./...

fmt:
	gofmt -w $(shell git ls-files '*.go')

# Fail if any tracked Go file is not gofmt-clean.
fmt-check:
	@out="$$(gofmt -l $$(git ls-files '*.go'))"; \
	if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

# Lint = formatting check + vet (no extra tooling required).
lint: fmt-check vet

# Diff hygiene: fail on whitespace errors. Plain `make diff-check` covers the
# working tree (staged and unstaged), the AGENTS.md hard requirement. With
# BASE set it covers the stacked diff against the base instead, so a clean
# checkout still validates PR/push content: make diff-check BASE=origin/main.
# CI passes the PR base (or the pre-push commit on push) the same way.
diff-check:
ifdef BASE
	git diff --check $(BASE) HEAD
else
	git diff --check
endif

# Versioned tools select the toolchain from their own modules when invoked with
# package@version. Read this module's go directive directly, without invoking
# the possibly stale Go toolchain or consulting a multi-module GOWORK. git grep
# works with both POSIX shells and cmd.exe, including GNU Make 3.81 on macOS.
# The target-specific export is shell-independent.
lint-static deadcode vulncheck vulncheck-windows: export GOTOOLCHAIN = $(GO_TOOLCHAIN)
lint-static deadcode vulncheck vulncheck-windows: export GOWORK = off

# The enabled linters live in .golangci.yml (unused, ineffassign,
# staticcheck); keep this target argument-free so the config stays the
# single source of truth.
lint-static:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run ./...

deadcode:
	go run golang.org/x/tools/cmd/deadcode@$(DEADCODE_VERSION) -test=false ./...

vulncheck:
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

vulncheck-windows:
	mkdir -p "$(CURDIR)/.cache/gobin"
	GOBIN="$(CURDIR)/.cache/gobin" go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
	GOOS=windows "$(CURDIR)/.cache/gobin/govulncheck" ./...

help:
	@echo "Targets: build (default; qg + quebragalho), release (cross archives + checksums), test, vet, fmt, fmt-check, lint, lint-static, deadcode, vulncheck, vulncheck-windows, diff-check"
