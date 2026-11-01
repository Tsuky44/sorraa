# sorraa

- Load the `sorraa` skill before designing, writing or reviewing anything here: it holds the work cycle, the architecture invariants and the conventions.
- Prove a change with `go run ./tools/dev check` (format, lint, generated-code drift, tests, web). After editing `api/openapi.yaml` or `internal/store/{migrations,queries}`, run `go run ./tools/dev generate`.
- Requirement status lives in `.claude/suivi/exigences.json`; update it in the commit that changes it.
- In Bash on this machine, Go is at `/c/Program Files/Go/bin`; add it to `PATH` when `go` is not found.

## Live instance (the user's server)

- The user runs sorraa in Docker on their server: `http://192.168.1.123:8787`, API under `/api/v1`. Use it, read-only, when chasing a bug and more information is needed than the code and the tests give (state of a media, its grabs, its events, the queue's effects).
- The API key is in `C:\Users\Mathis\Documents\api\sorraa-key.txt` (outside the repository). Read it into a shell variable and send it as `Authorization: Bearer <key>`; never print it, never copy it into a file of the project or a commit.
- Reads are free. Anything that acts (grab a release, search, import, fail a grab, change a setting) needs the user's yes first, every time.
- The server runs the image the user last pushed, not the working tree. When the user says they updated it, do not test inside this checkout: they have rebuilt the image, so test against the instance through the API. Until they say so, the instance still runs the old code: do not expect a fix to show there.
- The only call that removes a torrent from qBittorrent is a cleanup rule (ADR 0030); there is no direct access to qBittorrent itself. Never run or preview a rule on the live instance without the user's yes, and never switch one from rehearsal to real: say what to remove and let the user do it.

## graphify

This project has a knowledge graph at graphify-out/ with god nodes, community structure, and cross-file relationships.

Rules:
- For codebase questions, first run `graphify query "<question>"` when graphify-out/graph.json exists. Use `graphify path "<A>" "<B>"` for relationships and `graphify explain "<concept>"` for focused concepts. These return a scoped subgraph, usually much smaller than GRAPH_REPORT.md or raw grep output.
- If graphify-out/wiki/index.md exists, use it for broad navigation instead of raw source browsing.
- Read graphify-out/GRAPH_REPORT.md only for broad architecture review or when query/path/explain do not surface enough context.
- After modifying code, run `graphify update .` to keep the graph current (AST-only, no API cost).
- A committed graphify-out/graph.json is rewritten whole on every build, so a large diff to it in a pull request is expected. Do not flag it as churn or suggest skipping the graph rebuild or its hooks.
