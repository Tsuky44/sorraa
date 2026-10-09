# 0002. Project name and module path

- Status: Accepted
- Date: 2026-10-09

## Context

The requirements demand a name of the project's own, distinct from Sonarr and Radarr, whose names belong to their projects (section 14).

## Decision

The project is named **sorraa**. The Go module path is `github.com/Tsuky44/sorraa`. The single binary is `sorraa`.

## Consequences

Import paths are stable from the first commit. Sonarr and Radarr are named only in factual statements of compatibility (import, migration).

## Alternatives considered

- Deciding later: every import path would have to be rewritten.
