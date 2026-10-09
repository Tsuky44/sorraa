# 0006. Forward-only migrations embedded in the binary

- Status: Accepted
- Date: 2026-10-09

## Context

Updates must migrate the database automatically, after a backup, with a way back (section 11).

## Decision

Migrations are numbered SQL files in `internal/store/migrations`, embedded with `embed` and applied in order at start-up, one transaction each, recorded in a `schema_migrations` table. A migration that has been released is immutable; a change is a new migration. The way back is the backup taken before applying, not a down script.

## Consequences

One binary carries its whole schema history. There are no down migrations to keep correct. The migration runner is a few dozen lines owned by the project.

## Alternatives considered

- goose, golang-migrate: more features than needed and one more dependency in the start-up path.
- Down migrations: rarely tested, and unsafe for data once rows have been written in the new shape.
