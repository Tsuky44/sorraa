# 0028. OnyxHub abandoned, MediaHub the only companion

- Status: Accepted
- Date: 2026-10-29
- Supersedes 0017, 0021 and 0022 (the link to OnyxHub and its requests provider), and the OnyxHub clauses of 0018 and 0020.

## Context

ADR 0017 to 0022 built the integration around OnyxHub, a requests tool that was to replace MediaHub: a native requests API, a push of events and downloads to the API of OnyxHub (`/hub-link`), and a `sorraa` provider inside OnyxHub. OnyxHub is abandoned; MediaHub, which searches and takes media requests, is the only companion left. It will use sorraa in place of Sonarr and Radarr, by the choice of its administrator, and it speaks to sorraa through the generic parts of the API, not through a link sorraa keeps to it.

## Decision

- **The link to OnyxHub is removed**: `/api/v1/hub-link` and `/hub-link/test`, the `hub.push` job, the `hub.*` settings (a migration deletes them), the `hub_not_linked` problem and the settings page. sorraa no longer pushes anything to a companion; a companion reads the API, or follows the history with webhooks (ADR 0020).
- **What was generic stays, with no tool named in it**: the requests resource (ADR 0017, 0022), webhooks that follow the history (ADR 0020), API keys (ADR 0023) and accounts (ADR 0024). Their text keeps saying how they work; the examples of keys and webhooks now name MediaHub.
- **ADR 0017, 0021 and 0022 are superseded** and kept as written, as the record of why the link existed. ADR 0018 and 0020 stay accepted: only their clauses about OnyxHub (the native client, the receiver of webhooks) no longer apply, the model and the webhooks do.
- **MediaHub as the companion** is designed in its own ADR when the work starts: which of the requests and webhook routes it needs, and what it still lacks.

## Consequences

- No OnyxHub mention remains in the code, the contract or the interface; the ADR files named after it stay for the history.
- A database that held a link loses it silently at the next start; nothing else reads those settings.
- The progress of downloads is no longer pushed. A companion that wants it reads `GET /grabs`, whose progress the track job keeps current.

## Alternatives considered

- Renaming the link to a generic "companion link" and keeping the push: the shape of what MediaHub needs is not settled, and a push to an entry nobody has designed would be code nobody uses.
