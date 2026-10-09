# 0001. Record architecture decisions

- Status: Accepted
- Date: 2026-10-09

## Context

sorraa is a personal project that advances when time allows, so the reasons behind a choice are easily lost between sessions. The requirements document fixes Go, React with TypeScript, SQLite in WAL mode and a REST API, and leaves the rest open.

## Decision

Every structural decision (one that binds more than one package, adds a dependency or defines a persistent format) is recorded as a numbered ADR in `docs/adr/`, in English, with Context, Decision, Consequences and Alternatives considered. An accepted ADR is never rewritten: a new one supersedes it and cites it.

## Consequences

The history of the design is readable from the repository alone. Writing the ADR is a step of the work, done before the code.

## Alternatives considered

- A wiki or the commit log: neither keeps the rejected alternatives next to the code.
