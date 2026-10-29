# 0018. sorraa has its own model and API, and clients adapt to it

- Status: Accepted (its clauses about OnyxHub are superseded by 0028)
- Date: 2026-10-23
- Amends 0017 (the provider clause) and 0007 (MediaHub is replaced by OnyxHub, and the additive-only rule starts at the first release).

## Context

The specification set the goal of parity with Sonarr and Radarr, and ruled out compatibility with their API, but it still read as if sorraa were their merge and as if clients would be updated to look like them. The intent is stronger: sorraa is to be better on every point, not a clone, and nothing in it is shaped by what the *arr API happens to carry. The requests tool is now OnyxHub, which replaces MediaHub.

ADR 0017 asked OnyxHub to implement its existing `Radarr` and `Sonarr` TypeScript interfaces on top of sorraa. That keeps the *arr vocabulary (a movie with `hasFile`, a series with season statistics) in the middle of the integration and drops what sorraa knows beyond it.

## Decision

- **The API follows sorraa's model**: media made of units held in versions, scores and reasons on every decision, state per unit, files. When the API is in the way of a better tool, the API changes.
- **Until the first release, breaking changes to `/api/v1` are allowed** when they make the tool better: there is no client outside this repository and OnyxHub. The additive-only rule of ADR 0007 applies from the first release.
- **OnyxHub gets a native sorraa client** with sorraa's own types (requests, media, units, versions, grabs), next to its Radarr and Sonarr clients behind its own choice of provider. It does not implement the *arr interfaces on top of sorraa; where OnyxHub's screens need an *arr-shaped value, OnyxHub maps from sorraa's types.
- **Parity is the floor**: the work of section 4 still comes first, but no requirement is closed by imitating an *arr behaviour that a better one can replace.

## Consequences

- The specification states it (objective 3, sections 8 and 15), and MediaHub gives way to OnyxHub there and in the registry.
- OnyxHub carries two clients and a choice between them; the rest of it reads a small interface of its own, not either *arr's.
- Anything sorraa learns (versions, scores, per-unit state) can reach OnyxHub without being squeezed into the *arr shapes.

## Alternatives considered

- Keeping the provider clause of 0017: faster to plug in, but the *arr shapes become the ceiling of what the two can say to each other.
- An *arr-compatible facade: ruled out by section 15 and by the intent above.
