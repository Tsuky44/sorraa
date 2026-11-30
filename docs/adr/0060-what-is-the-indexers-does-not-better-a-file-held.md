# 0060. What is the indexer's does not make a release better than a file held

- Status: Accepted
- Date: 2026-11-30

## Context

Two kinds of condition of a custom format are about the offer of a release, not about its content: a flag its indexer gives it (free of ratio) and the name of the indexer that offers it. A profile scores them to prefer, between two releases worth the same, the one that costs no ratio or that comes from a tracker.

That score was counted when a release is weighed against the file a version holds. The file has neither: a flag and an indexer are not kept with it (ADR 0057), and the file the release becomes scores without them. So the very release the library holds, offered free of ratio, scored its flag above the file: 1540 against 1500 on the user's server on 2026-11-30, once the score kept counted the size (ADR 0059). The gain the profile asks for there is 50 and nothing was taken; the gain asked for by default is 1, and with it the same file would be downloaded again each time its release is offered with a flag, replace itself, and score without the flag once more.

ADR 0057 and ADR 0059 noted that the flag counts for the release alone, and left it there.

## Decision

- **A release is weighed against a file held as the file it would become**: by the score of its custom formats without what is its indexer's, the flags and the name of the indexer. That score decides whether it betters the file held, by how much (the gain the profile asks for), and is the one a rejection for too small a gain names. A season pack is weighed the same against each episode held.
- **The whole score still ranks the releases among themselves** and is still the one the least score of the profile is asked of: a flag goes on preferring one release to another, and a profile can still refuse what an indexer offers.
- **A decision says both when they differ** (`fileFormatScore`, absent otherwise), and the gains kept with a grab are worked out from the score as a file: a grab is not said to gain a score it will not hold.

## Consequences

- A release the library holds is not taken again for its flag, whatever the gain the profile asks for.
- A flag no longer tops up a real gain that was just under the gain asked for: a release 45 points better than the file held, with a flag worth 40, is refused by a profile that asks for 50.
- A format that scores the releases with no flag (a condition negated) counts for every file and for every release as a file: it was already in the score kept with the files.
- Nothing changes for a unit that holds no file.
- The consequence ADR 0057 drew for a flag no longer arises at a search; an import compares two files, as before.

## Alternatives considered

- **Keeping the flag with the file**, so that the release it came from scores the same: the same content offered with a flag elsewhere, or a file that came from a folder, would still be bettered by a flag alone.
- **Leaving the flag out of the score of a release altogether**: it could no longer rank two releases, which is what it is scored for.
- **A greater gain asked for by default**: it hides the case for the profiles that keep the default and changes what every other gain is worth.
