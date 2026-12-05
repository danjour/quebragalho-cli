# Repository Guidelines for QG

## Required Validation

From the repo root, before commit, PR, or task completion:

`make lint test lint-static vulncheck diff-check` + `go run ./cmd/qg-release build` + `go run ./cmd/qg-release smoke`
`make lint` = `fmt-check`+`vet`, `make test` = race suite, `make lint-static` blocks in CI. Fix failures; report exact ones the environment blocks.
