# sorraa

- Load the `sorraa` skill before designing, writing or reviewing anything here: it holds the work cycle, the architecture invariants and the conventions.
- Prove a change with `go run ./tools/dev check` (format, lint, generated-code drift, tests, web). After editing `api/openapi.yaml` or `internal/store/{migrations,queries}`, run `go run ./tools/dev generate`.
- Requirement status lives in `.claude/suivi/exigences.json`; update it in the commit that changes it.
- In Bash on this machine, Go is at `/c/Program Files/Go/bin`; add it to `PATH` when `go` is not found.

## graphify

This project has a knowledge graph at graphify-out/ with god nodes, community structure, and cross-file relationships.

Rules:
- For codebase questions, first run `graphify query "<question>"` when graphify-out/graph.json exists. Use `graphify path "<A>" "<B>"` for relationships and `graphify explain "<concept>"` for focused concepts. These return a scoped subgraph, usually much smaller than GRAPH_REPORT.md or raw grep output.
- If graphify-out/wiki/index.md exists, use it for broad navigation instead of raw source browsing.
- Read graphify-out/GRAPH_REPORT.md only for broad architecture review or when query/path/explain do not surface enough context.
- After modifying code, run `graphify update .` to keep the graph current (AST-only, no API cost).
- A committed graphify-out/graph.json is rewritten whole on every build, so a large diff to it in a pull request is expected. Do not flag it as churn or suggest skipping the graph rebuild or its hooks.
