# 0013 — Job queue as rows of work still to do

- Status: accepted
- Date: 2026-10-09

## Context

Section 6 of the specification asks for an internal scheduler with a queue persisted in the database, and NF-03 for deferred work that resumes after a brutal stop. The first user is the periodic refresh of metadata (EF-07); RSS reading, grabs and imports will follow.

The process is single, SQLite has one writer (ADR 0004), and the work is I/O bound on rate-limited third parties.

## Decision

A `jobs` table holds one row per piece of work **still to do**: `kind`, `key` (what it works on), `run_at`, `attempts`, `last_error`. `(kind, key)` is unique: queueing work that is already queued changes nothing.

- `internal/jobs` runs the due rows one at a time, oldest first, through the handler registered for their kind at wiring time. It polls the table; nothing is kept in memory between two polls.
- A row is deleted only after its handler returned without error. There is no "running" state: a job in progress when the process dies is still a row, and runs again at the next start. **Every handler is therefore idempotent.**
- A failed job stays, with one more attempt and its error, and comes back after an exponential delay (1 min doubling, capped at 1 h). After 5 attempts it is given up and logged as an error.
- A periodic job is an ordinary row that is rescheduled at `now + interval` instead of deleted. At start, the runner queues each periodic kind if it is not there: a restart neither loses the schedule nor runs it early.
- Use cases queue work through a port they declare; `internal/store` implements it.

## Consequences

- No state to repair after a crash, and the schedule survives restarts with no extra table.
- At-least-once execution: a handler that is not idempotent is a bug.
- Lanes bound the concurrency: see the amendment below.
- Amended: jobs run beside each other, each in a lane (by default its own kind, one at a time). The kinds that decide which release is taken share one lane of one, or two jobs could take the same release; imports have a lane of two. While a job runs its row is rescheduled five minutes ahead (renewed if it runs longer), so the queue goes on past it and a service that dies meanwhile finds it due again soon. Without it, the copy of a season stopped the tracking of the downloads and every search.
- A job has no payload beyond its key. A kind that needs more gets a column in a later migration.
- Finished jobs leave no trace here: what happened to a media belongs to its history (EF-41), not to the queue.
- A change of handler semantics must cope with rows queued by the previous version; a row of an unknown kind is dropped with a warning.

## Alternatives considered

- **A `state` column (pending, running, done, failed)** with a recovery pass at start: more to keep consistent for no gain with a single worker.
- **In-memory timers only**: simplest, but a restart forgets what was due and a crash loses queued work, against NF-03.
- **An external queue or a library**: a dependency and a second store for a need a table covers.
