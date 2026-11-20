# 0035. What decisions remember: the first sighting of a delay, and blocked releases by identity

- Status: Accepted
- Date: 2026-11-20

## Context

Two decisions of the engine depended on state that was not kept, or kept too thinly.

- **The delay of a profile** (EF-14) counted from the oldest accepted release still in the page of the feed. Nothing was stored. A feed page holds the last hundred releases or so: once the first release of a unit left it, the delay started again from the next one, and on a busy indexer it could never end.
- **The blocklist** (EF-15) compared the name of a release only. The same torrent posted again under another name, or offered by a second indexer with a slightly different name, was taken again after it had failed; a release renamed by an indexer was not recognised either.

## Decision

- **First sightings are rows** (`release_sightings`, migration 0038): per unit and per version, the first moment an accepted release was seen while its profile delays — the oldest publication among the releases seen then, or the moment of the reading. An earlier sighting replaces a later one. `QualityProfile.DelayUntil` counts the delay from it, or from an older release still in the feed. Only units whose profile delays are recorded.
- **A grab forgets them**, in the transaction that records it: the unit grabbed, the episodes of a season grabbed, every unit of a media grabbed whole. The next accepted release then waits a full delay again, as an upgrade should.
- **A blocked release keeps its identity** (`info_hash` and `guid` of `blocked_releases`, migration 0039), taken from the grab when its download fails: the info hash of a torrent, which a qBittorrent grab already knows by, and the identifier the indexer gave the release, with the name of that indexer. The engine rejects as `blocklisted` a release whose name, info hash (whatever its case) or GUID at the same indexer is on the blocklist of the media. A GUID is compared within its indexer only: two indexers may number their releases alike.
- Releases blocked before this change keep their name alone, and are matched by it as before.

## Consequences

- A delay ends at most `delayHours` after the first accepted release of a unit, whatever the feed shows meanwhile.
- A sighting stays while nothing is grabbed for its unit; if the unit stops being wanted without a grab (a file imported by hand), a later release finds its delay already over. That is the same outcome as the delay running out, and it is cleared by the next grab.
- The info hash of a usenet release is empty and its GUID is what identifies it; a torrent is recognised by its info hash on any indexer.
- The blocklist port returns identities instead of names; the API lists them with the name as before.

## Alternatives considered

- **Reading more pages of the feed** to find the oldest release again: more calls against the limits of the indexers, and still no bound.
- **Keeping the sightings in memory**: lost at every restart, which would start every delay again.
- **Blocking by the GUID alone, across indexers**: a GUID is only unique within the indexer that gave it.
