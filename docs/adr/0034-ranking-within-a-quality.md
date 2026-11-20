# 0034. Ranking within a quality: health first, then score, size, indexer and protocol

- Status: Accepted
- Date: 2026-11-20

## Context

`CompareDecisions` ranked the releases of a search, and of a feed, in a strict order: accepted, wanted language, several audio tracks, quality, score of the custom formats, revision. The seeders came last, in the search itself, and a profile asks for none by default. A torrent with one seeder and one more point of score went before the same quality with five hundred seeders: it was grabbed and never finished. The size of a release, the priority of the indexer and the protocol played no part, and nothing in the `Decision` said why one release came before another of the same quality.

A season pack was also accepted, and ranked by its quality, when one episode was looked for: a search for one episode could grab a whole season.

## Decision

- **The language and the quality keep their strict order.** A release in a better language tier or of a more wanted quality comes first whatever else is said of it.
- **A season pack weighed for one episode** follows a rule of the profile, `packForEpisode`: `accept` ranks it like the episode, `after_episodes` (the default) takes it but ranks it after every release of the episode itself, whatever their quality, and `reject` turns it away with the typed reason `pack_for_episode`. A pack searched for its season, and the feed, which places a pack on its season, are not concerned: the sweep keeps searching a season through its pack.
- **Within a quality**, in this order:
  1. **Health**, in tiers: `healthy` (at least 5 seeders), `weak` (1 to 4), `dead` (none). A release that tells no seeders, a usenet one, stands with the healthy ones. Tiers, not the count, so that the score still decides between two healthy torrents.
  2. The **score of the custom formats**, then the **revision**, as before.
  3. The **size against the ideal of the quality**, per minute of content: `near` (from two thirds of the ideal to one and a half times it), then unknown, then `far`. Each quality has a usual ideal (45 MB per minute for WEB-DL 1080p, 90 for Bluray 1080p, 500 for Remux 2160p…); a profile may state its own per quality (`preferredPerMinute`, next to the size limits).
  4. The **priority of the indexer**, 1 first; an indexer without one stands at the default (25).
  5. The **protocol the profile prefers** (`preferredProtocol`), none by default.
  6. In the search itself, as before: the most seeded, then the most recent.
- **Every criterion is in the `Decision`**: `afterEpisodes`, `health`, `sizeFit` with `perMinute` and `idealPerMinute`, `indexerPriority`, `protocol` and `protocolPreferred`. What is not known is left out. The interactive search shows them under each release.
- The new rules live in the release rules document of the profile; a document written before them reads as the defaults, so no migration is needed.

## Consequences

- A dying torrent no longer wins on a point of score; a dead one still stays acceptable, last of its quality, unless the profile asks for a least number of seeders.
- The size, the indexer and the protocol only settle between releases that stand the same on everything before them: a profile that wants a size has to say so with its limits, as before.
- A search for one episode prefers the episode; a profile that never wants a pack for one episode can say so.
- The simulation bench gains a ranking part (`ranking.txt`), so that a change of this order shows as a difference to review.

## Alternatives considered

- **Health, size, indexer and protocol all before the score**: the score of the custom formats would then almost never count, since two releases rarely share a size or an indexer; the score is how a profile says what it wants of a release.
- **Seeders as a number before the score**: 501 seeders would beat 500 with a better score; the tiers keep the score deciding between two torrents that will both download.
- **Rejecting dead torrents by default** (a least of one seeder): it would hide releases a tracker reports badly, and change what existing profiles take; the last place is enough to keep them from being chosen when anything else exists.
