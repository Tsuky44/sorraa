# 0017. A native requests API for OnyxHub

- Status: Superseded by 0028
- Date: 2026-10-23

## Context

OnyxHub, the companion web app of the Onyx media server, takes media requests (TMDb) and sends them to Radarr and Sonarr over their v3 API. It reads their library for availability, their queue for progress, their calendar for releases, and their webhooks for state changes. The goal is for sorraa to take their place while OnyxHub can still use Radarr and Sonarr when its owner wants to.

Section 15 of the specification rules out any compatibility with the Sonarr and Radarr API, and EA-06 asks for a requests API (create, follow, cancel, webhooks of state). A facade imitating the *arr API would carry only what that API can carry; sorraa knows more (versions, scores, per-unit state, files) and that is the interconnection worth having.

## Decision

- sorraa exposes a **requests resource** under `/api/v1/requests`: `POST` (create), `GET` (list, filtered by `tmdbId`, `kind`, `requester`), `GET /{id}`, `DELETE /{id}` (cancel). A request is one media, the seasons asked for (none for a film), and who asked (a display name and an opaque reference of the caller's own).
- **Creating a request does everything the *arr pair did in OnyxHub's code**: it adds the title when the library lacks it, monitors the units asked for without unmonitoring others, and queues the search. Asking twice for what is already requested is not an error and returns the existing request.
- **The state of a request is derived, never stored**: per season (or for the film) `pending`, `processing` (a grab is active or waits to be imported), `partial` or `available`, and an overall one. It comes from the units and grabs, as the status of a unit already does.
- **OnyxHub gets a `sorraa` provider next to Radarr and Sonarr**, implementing the same TypeScript interfaces (`Radarr`, `Sonarr`) so the rest of OnyxHub does not branch on the backend. The choice is a setting. OnyxHub keeps its own requests table and its identity of the requester (ADR-0001, ADR-0012 of OnyxHub); sorraa keeps the requester as data it can show and carry to webhooks.
- Following work, in this order: API keys (API-01, NF-04) so the service can listen beyond the loopback, signed outgoing webhooks (API-03) carrying `tmdbId`, `kind`, seasons and imported paths, the OnyxHub provider.

## Consequences

- The requests API is the contract OnyxHub, and any other request tool, builds on; it changes additively like the rest of `/api/v1`.
- Until API keys exist the service keeps listening on the loopback only, so OnyxHub reaches it only from the same machine.
- A request holds no state of its own beyond who asked and what: nothing to keep in sync with the library.
- `acceptOtherLanguage` of EA-06 is not part of this first resource; it is added when the engine reads it.

## Alternatives considered

- A Sonarr/Radarr-compatible facade: fastest to plug in, limited to the *arr vocabulary, contrary to section 15.
- Letting OnyxHub compose `POST /media`, `PATCH` of units and `POST /media/{id}/searches` itself: three calls and the idempotence rules would live in every client.
