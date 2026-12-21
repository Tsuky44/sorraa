# 0082. A release another file took the place of is not taken again

- Status: Accepted
- Date: 2026-12-21
- Amends 0057 (an import does not replace a file by a lesser one).

## Context

From 2026-12-18 to 2026-12-21 the user's server took the same two releases of one film in turn, every twenty minutes or so: 119 grabs, each imported in the place of the other, some 850 GB copied and as much sent to the trash.

- One release says `WEB` in its name, read as WEBDL-2160p, and scores 3000. Its file was recorded as WEBRip-2160p: what a file says of itself comes before what its release says.
- The other is WEBDL-2160p both ways, and scores 2100.

With the second held, the first is of the same quality and scores better: taken. Once imported it is a WEBRip, which the profile ranks under WEBDL: the second is taken for its quality. Each decision is right for what the name of the release says, and the name is wrong every time.

Two guards let it through:

- The engine refuses the release the file held came from, and that one only. It knows nothing of the one before.
- ADR 0057 lets the choice stand at the import when the file held is still the one the release was weighed against, without looking at whether the file that arrives is what was chosen.

Another film showed the second alone: a release named `REMUX`, whose file was recorded as Bluray-1080p, replaced a better Bluray-1080p (2500 by 2000).

## Decision

- **The engine is told the releases already tried for a version** (`Target.Tried`): those of its grabs that were imported, and those whose import left the file out because the one held is better (`not_an_upgrade`). They are recognised as the blocklist recognises a release: the name, the info hash, or the GUID at the same indexer.
- **A release already tried replaces no file held**, whatever its name promises. The reason is `superseded`. It is said only when nothing else already keeps the release from replacing the file, and per episode for a season pack.
- **A season pack already tried brings none of the missing episodes**, as one a held episode came from (ADR 0072 and its fix of 2026-12-16): what it holds, the library was given.
- **At an import, the choice stands only for the file that was chosen**: when the quality of the file is not the one its release was weighed at, the file is compared with the one held, as when the file held changed. It goes in if it is still the better one, and is left out with `not_an_upgrade` otherwise.

## Consequences

- No two releases, nor any longer chain of them, can replace each other for ever, whatever makes a release and its file differ: the quality, the audio tracks, the score.
- What a user picks by hand stays: the release it replaced does not come back by itself. Taking a release by hand from a search is still possible, tried or not.
- A film or an episode the version holds no file for takes any release again: deleting a file is enough to have it fetched again.
- When the profile or the custom formats change so that a release tried before would now win, it is not taken by itself. It has to be taken by hand.
- The memory is that of the grabs: a grab forgotten (ADR 0039) gives its release another chance.
- A lesser file that already took the place of a better one is not put right: the better release was tried too, and is to be taken by hand.

## Alternatives considered

- **Weighing a release tried before as the file it became**, kept in the history: it would let a changed profile take it again. Events can be deleted, their score is that of the day, and a release whose import was refused left no file to read.
- **Putting the release on the blocklist**: it did not fail, and the blocklist holds for a unit that has no file any more.
- **A longer pause after an upgrade**: the loop goes on, slower.
- **Believing the name of the release over that of its file**: the file is more often the one that is right, and a pack named after its best episode would lie about the others.
