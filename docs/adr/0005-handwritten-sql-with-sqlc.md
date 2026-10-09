# 0005. Hand-written SQL, typed by sqlc

- Status: Accepted
- Date: 2026-10-09

## Context

Queries over a large library must be readable, indexable and reviewable (NF-01). The data model is unusual enough (media, units, versions) that an ORM would be worked around more than used.

## Decision

SQL lives in `internal/store/queries/*.sql`. `sqlc` generates typed Go from it into `internal/store/sqlcgen`. Only `internal/store` imports the generated package and it maps rows to `core` types. Generated code is committed and checked for drift.

## Consequences

Every query is plain SQL that can be run and explained by hand. A schema change that breaks a query fails at generation, not at run time.

## Alternatives considered

- An ORM (GORM, ent): hides the SQL that NF-01 requires us to control.
- `database/sql` by hand: the same SQL with hand-written scanning, a recurring source of bugs.
