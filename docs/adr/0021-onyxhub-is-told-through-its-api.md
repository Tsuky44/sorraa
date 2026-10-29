# 0021. OnyxHub is told through its API

- Status: Superseded by 0028
- Date: 2026-10-23

## Context

ADR 0020 lets any receiver follow the history with signed webhooks. For OnyxHub that is the wrong tool: a webhook carries only what *happens* (an event), never how far a download is, and its receiver is a public entry guarded by a shared secret in a URL or a header. OnyxHub already has an authenticated API for the Onyx server (a bearer integration key); sorraa should speak to that.

## Decision

- **sorraa is linked to one OnyxHub**: its address and the integration key of OnyxHub, kept in the settings, the key sealed (ADR 0014) and never returned. `/api/v1/hub-link` (read, replace, remove) and `/hub-link/test`.
- **A job (5 seconds) pushes to the API of OnyxHub**, each call a `POST` of JSON with `Authorization: Bearer <key>`:
  - `/api/integration/sorraa/events`: the events of the history above the cursor of the link, oldest first, in batches of 50, in the shape of `WebhookPayload` (requests of the media included). The history stays the outbox (ADR 0020): the cursor moves after each accepted batch, a refusal stops there and is recorded (`lastError`), the next pass tries again. Linking starts after the last event.
  - `/api/integration/sorraa/downloads`: the downloads under way, **whole** (a report replaces what OnyxHub knew): per download the media (TMDb id, kind), season, release, state, progress, size, bytes left, speed, ETA. Sent when it differs from the last report and at least every minute, so OnyxHub can drop a report that stops coming.
- Both entries answer 2xx when taken. An empty list of events proves the link (`/hub-link/test`).
- The webhooks of ADR 0020 stay for other receivers; OnyxHub no longer needs one.

## Consequences

- Download progress reaches OnyxHub without it asking Radarr, Sonarr or qBittorrent: it reads what sorraa last said.
- Latency is at most 5 seconds for events and progress.
- A report is a snapshot: an OnyxHub that was down gets the current state at once, and the events it missed in order.
- The key of OnyxHub is a second place where it is stored (OnyxHub keeps it too); rotating it means setting the link again.

## Alternatives considered

- Adding download progress to the webhook deliveries: progress is a state, not an event; sending it as events would flood the history or drop the "now".
- OnyxHub polling the sorraa API for the queue: it has to know when to ask, and sorraa listens on the loopback only until API keys exist (ADR 0017).
