# 0004. Pure-Go SQLite driver, one writer

- Status: Accepted
- Date: 2026-10-09

## Context

SQLite in WAL mode is decided (section 15). The service ships as one binary for amd64 and arm64 on Linux, Windows and macOS (NF-08) and must lose nothing on a hard stop (NF-03).

## Decision

Use `modernc.org/sqlite`, a cgo-free driver, through `database/sql`. Open two pools on the same file: a write pool limited to one connection and a read pool. Every connection sets `journal_mode=WAL`, `foreign_keys=ON`, `busy_timeout` and `synchronous=NORMAL`. Transactions are short and never span network or file I/O.

## Consequences

Cross-compilation needs no C toolchain and the Docker image needs no libc. Writes are serialised in the application, so `SQLITE_BUSY` cannot surface under load. The driver is slower than the C library on some workloads: NF-01 (10 000 media listed in under 2 s) is to be measured before the choice is considered final.

## Alternatives considered

- `mattn/go-sqlite3`: the reference driver, but requires cgo and a C cross-toolchain per target.
- PostgreSQL: ruled out for v1 by the requirements.
