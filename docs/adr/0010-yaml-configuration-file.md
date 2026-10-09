# 0010. YAML configuration file applied at start-up

- Status: Accepted
- Date: 2026-10-09

## Context

Configuration must be exportable to a versionable text file and applicable at start-up (EA-08), alongside environment variables for deployment settings (section 11).

## Decision

Process settings (listen address, data directory, base URL, secrets key) come from environment variables prefixed `SORRAA_`. Declarative configuration (profiles, formats, indexers, clients) is exported to and applied from a YAML file; it is implemented with EA-08, not before.

## Consequences

Deployment follows the conventions of the target platforms (Docker, Unraid). The YAML schema is a persistent format and will get its own ADR when it is designed.

## Alternatives considered

- JSON: no comments, which a hand-maintained configuration needs.
- TOML: less familiar to the self-hosting audience than YAML.
