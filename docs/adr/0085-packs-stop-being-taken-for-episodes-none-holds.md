# 0085. Packs stop being taken for episodes no pack holds

- Status: Accepted
- Date: 2026-12-23
- Amends 0072 (a season pack counts the episodes it brings) and 0082 (a release tried is not taken again).

## Context

A season pack is worth taking for the episodes the library lacks (ADR 0072). TMDb counts in some seasons episodes no release holds: a second season kept in the first (Mashle, The Apothecary Diaries), shorts, episodes cut otherwise. A pack is taken for them, brings none, and is not taken again since ADR 0082; the pack of the next group is, then the next one. On the user's server that made about 100 GB of downloads for nothing.

The failed import that each left kept the season busy, which hid the loop. ADR 0084 frees the season, so the loop has to end.

## Decision

- **An episode missing no longer counts for a pack once two packs of its season were tried without bringing it**: two releases of different names, for that version, whose import ended (`imported` or `unneeded`).
- **Only packs taken 14 days after the episode came out, or later, count**: one taken while the season was coming out could not hold it.
- **Only the packs are concerned**: the episode is still searched by itself, a pack that improves enough of the episodes held is still taken, and any release can be taken by hand.

## Consequences

- At most two packs are downloaded for episodes that do not exist as such.
- An episode deleted from a season two packs of which were imported comes back by the search of the episode, not by a third pack. A season emptied takes any pack, as before: nothing is held.

## Alternatives considered

- **One pack instead of two**: a single pack may be incomplete.
- **Comparing the number of files of the pack with the season**: the indexers do not say it, and the torrent is only known once taken.
