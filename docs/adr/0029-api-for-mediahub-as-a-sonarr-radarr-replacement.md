# 0029. The API MediaHub needs to replace Sonarr and Radarr

- Status: Accepted
- Date: 2026-10-30
- Builds on 0018 (own model), 0020 (webhooks follow the history), 0023 (API keys) and 0028 (MediaHub the only companion).

## Context

ADR 0028 left it open what MediaHub still lacks to use sorraa in place of Sonarr and Radarr, at the choice of its administrator. Read against what MediaHub does with those two (look a title up by its TVDB or TMDb number, add it, ask where it stands, follow its download, remove it, hear of an import), the generic API of sorraa already carried requests, media, grabs, a calendar, signed webhooks and API keys. What it lacked:

- a title is known by one number only (TMDb), while MediaHub speaks TVDB for series and IMDb for both;
- no call proves a key: `/health` is open, and a wrong key passes wherever none is needed;
- no way to ask where a title stands without listing the library, or to ask for a page of titles at once;
- a request does not say how far its download is, nor how many episodes of a season are held;
- a request that moves without a grab or an import (a file removed, a rescan, a season that came out) is told to nobody;
- a delivery names the media by TMDb number and the file only in a free message.

## Decision

Same model, same style as the rest of `/api/v1` (ADR 0018): additions, no *arr vocabulary.

- **A title is named by exactly one of `tmdbId`, `tvdbId` (series) and `imdbId`** wherever one was named by `tmdbId`: `POST /media`, `POST /requests`, `GET /titles` (which now also looks a title up by number, one call to the source, without seasons), and the filters of `GET /media`. `media` stores the TVDB and IMDb numbers the source gives (`external_ids`); a migration makes every media due for a refresh, which brings them in, and the refresh keeps them current. A number that is not TMDb's is resolved through the source (`/find`) when the library does not hold the title; a held title is answered from the library.
- **`GET /system`** is the call to test a connection: authenticated like every call but `/health`, it also answers 401 for a key it does not know **even where keys are optional**, which is what proves a key, and it says version, `apiVersion`, `capabilities` (names of features, for a client to adapt to) and how the call was recognised. The guard now looks at a presented key whatever the access rule; the rule itself is unchanged.
- **`GET /availability` and `POST /availability-queries`** (a batch of at most 100, a read sent as a `POST`) say where a title stands: `absent`, or `pending`, `processing`, `partial`, `available` with its seasons (monitored or not, episodes held, released and total), the progress of its downloads and why nothing is downloading. Availability reads the library only: a title the library lacks is `absent` without the source being asked, which is exact for `tmdbId` and, for the other numbers, holds once the refresh has brought them in.
- **A request, and the `requests` of a delivery, carry `progress` (0 to 1, by size over the downloads under way for what it asks, a download waiting to be imported counting as whole), `etaSeconds`, and per season `episodesHeld`, `episodesReleased` and `episodesTotal`**; a delivery also carries `requesterRef`, as it was given. `RequestDraft` takes `rootFolderId` and `qualityProfileId`, used when the request adds the title (an unknown profile refuses the request before anything is added).
- **A new event `request_changed`** is delivered when the state of a request, overall or of a season, differs from the one its companion was last told. The state is derived, not stored (ADR 0017), so the webhook pass first compares: each request keeps the digest of the state it was last known in (`requests.state_digest`), and a difference writes one event in the history, with the request it is about, in the same transaction that moves the digest. A request without a digest, made by an earlier version, is only remembered. A download that merely advances changes no state and no digest. The event is for the webhooks: `GET /events` and the history of a media leave it out, since it says nothing that was done to the library.
- **Deliveries tell more**: the media carries `tvdbId` and `imdbId`, the unit its `title`, an `imported` or `upgraded` event its `path` (relative to the root folder of the version) and a `request_changed` its `requestId`. `GET /calendar` entries carry the three numbers of their media.
- **A file is also given with its absolute path**, beside the relative one that stays: `absolutePath` on an `imported` or `upgraded` delivery, on the files of a media and on the files an import reports, being the path under the root folder as sorraa sees it. Onyx receives an absolute path from Sonarr and Radarr, and a path relative to a root folder lets it find nothing. A delivery omits it when the media no longer holds a file at that path (replaced or removed since the event), the relative `path` standing alone.
- **Deletion, the signature and the keys are unchanged**: `DELETE /media/{id}?deleteFiles=true`, `DELETE /media/{id}/seasons/{n}?deleteFiles=true`, the HMAC-SHA256 over the timestamp, a dot and the body, and keys made from the interface or with a key.

## Consequences

- The contract is additive: `tmdbId` is no longer required in `POST /media` and `POST /requests` (exactly one number is, checked by the service), and `RequestSeason` gains required fields in responses, which a client only reads.
- A webhook pass reads every request each time (it already ran every 15 seconds): one media and its grabs per request, on the read pool. The cost grows with the requests, which are few, and is kept off the write path.
- The first refresh after the upgrade reads every media from the source again, as the twice-a-day refresh does for the media that are due.
- A companion that wants a download's detail still reads `GET /grabs`; `progress` is the sum it would compute.

## Alternatives considered

- Imitating the *arr routes (`/series/lookup?term=tvdb:…`, `/queue`, `/command`): fastest for MediaHub, but contrary to ADR 0018, and it would carry only what that API can say.
- Telling `request_changed` from the grabs and imports alone: it misses a rescan, a deleted file and a season that comes out, which are what the companion asked about.
- Storing the state of a request instead of a digest: a second source of truth for what the units and grabs already say.
- Resolving absent TVDB and IMDb numbers through the source in `/availability`: one call to the source per title of a batch, for a read that is meant to be cheap.
