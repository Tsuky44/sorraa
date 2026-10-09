# 0009. React web interface embedded in the binary

- Status: Accepted
- Date: 2026-10-09

## Context

Delivery is one container and one port (section 11). The interface is React with TypeScript (section 6), in French and English, accessible from the keyboard (UI-08, UI-09).

## Decision

The interface is a Vite single-page application in `web/`, TypeScript in strict mode. Its production build is copied to `internal/webui/dist` and embedded with `embed`; the server serves it at the base URL and falls back to `index.html` for client-side routes. It talks to `/api/v1` only, through types generated from the contract.

## Consequences

One artefact to ship. A binary built without the web build still starts and serves the API.

## Alternatives considered

- A separate web container: two artefacts and two ports, against section 11.
- Server-rendered pages: the interface would stop being a client of the public API.
