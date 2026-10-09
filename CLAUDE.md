# sorraa

- Load the `sorraa` skill before designing, writing or reviewing anything here: it holds the work cycle, the architecture invariants and the conventions.
- Prove a change with `go run ./tools/dev check` (format, lint, generated-code drift, tests, web). After editing `api/openapi.yaml` or `internal/store/{migrations,queries}`, run `go run ./tools/dev generate`.
- Requirement status lives in `.claude/suivi/exigences.json`; update it in the commit that changes it.
- In Bash on this machine, Go is at `/c/Program Files/Go/bin`; add it to `PATH` when `go` is not found.
