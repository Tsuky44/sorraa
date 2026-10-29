# 0022. OnyxHub asks for and removes titles through the API

- Status: Superseded by 0028
- Date: 2026-10-23

## Context

ADR 0017 gave OnyxHub a requests resource, and ADR 0021 the way sorraa reports to OnyxHub. The other way was missing pieces: OnyxHub must ask for only some seasons of a series, stop the search for a season or a whole series, and remove a season or a series from the library, files included, all through the API.

## Decision

- **`DELETE /requests/{id}`** takes `seasons` (withdraw only those; the request goes with its last season) and `stopSearching`. With it, the library stops looking for what was withdrawn, unless another request still asks for it. Without it the request is forgotten and monitoring stays as it was (the former behaviour). Withdrawing is about the search: what the media holds stays.
- **`DELETE /media/{id}?deleteFiles=`** removes the media from the library with its requests, grabs and history. With `deleteFiles` its files go to the trash of their root folder (`.sorraa-trash`, recoverable); without, they stay on the disk, no longer known.
- **`DELETE /media/{id}/seasons/{season}?deleteFiles=`** removes a season: no longer searched, out of the requests of the series (which go with their last season), its files to the trash with `deleteFiles`. The series and its other seasons stay; the season's units stay too, unmonitored, so a refresh does not bring it back as wanted.
- **OnyxHub** has a `sorraa` setting (address, optional key). When the address is set, its requests, their removal and the complete removal of a media or a season go to these entries instead of Radarr and Sonarr. A request carries the seasons asked for; the requester reference is the Onyx account identifier.

## Consequences

- A download already under way for a removed season is not cancelled in the download client; it ends and is not imported for a media that is gone, or is left unmonitored.
- Files are never deleted for good: the trash is the only way out, as for replaced files (ADR 0016).
- sorraa has no API keys yet (API-01): until then OnyxHub reaches it only where it listens.

## Alternatives considered

- OnyxHub composing `PATCH` of units itself: several calls, and the rule "unless another request asks for it" would live in the client.
- Deleting files for good: no way back from a wrong click on a library.
