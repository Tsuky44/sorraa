# 0066. A stuck download gives way to another release

- Status: Accepted
- Date: 2026-12-04
- Builds on 0039 (giving up), 0050 (pace of the follow), 0054 (since when a grab is in its status), 0063 (two grabs for the same thing).

## Context

On 2026-12-04 the user's queue held 176 grabs stalled, 175 of them from one tracker, taken while their release had no seeder (122) or fewer than five (54), some of them stalled for 117 hours. 162 of their films and episodes had no file and no other grab. Nothing would ever have changed: a stalled grab is never failed on its own, and every search leaves out a unit a download is under way for (the feeds, the scheduled search, the search of a media). The profiles asked for no seeder at all (`minSeeders` 0): the health of a release only ordered the releases, so a dead one was taken when it was the only one.

The user does not want such a torrent removed: it may come back, and it is better than what can be found instead.

## Decision

- **A grab stalled for 24 hours without a break is stuck** (`core.StuckAfter`, from its `StatusSince`, which a return to downloading moves). It stays followed and is imported should it complete; the import replaces a lesser file with it, as any upgrade, and refuses it when what is held is as good.
- **A stuck grab no longer holds its unit against a search** (`core.Holding`): the feeds, the scheduled search and the search of a media look for it again. When a grab becomes stuck, between two looks of the follow, a job (`grab.stuck`) looks for another release at once and takes the best one accepted, lower than the stuck one or not; the release of a stuck grab, still first in the search, is passed over (at most five tried). Nothing found: the scheduled search tries again at the pace of its misses (1 h, 6 h, 24 h, then daily). Nothing is looked for while another download holds the unit.
- **Three stuck grabs for a unit and version hold it again** (`core.StuckLimit`): nothing more is looked for, and the third tells it once by the event `download_stuck` (message: how many), which the notifications give to a person's service and the webhooks to a machine. The torrents are not removed.
- **Its user can relaunch the search past a stuck grab** (action `relaunch` of `POST /grab-actions`, button "Relancer la recherche" of the queue): the grab keeps when (`relaunched_at`, migration 0056), the limit is lifted off its unit for as long as that grab is kept, and the job runs at once. A grab that is not stuck answers `grab_not_stuck`.
- **A new profile asks for two seeders at least** (`core.DefaultMinSeeders`). Profiles that exist keep theirs.

## Consequences

- A stuck torrent and its replacement download side by side; if both complete, the better one ends in the library and the other import is refused or replaces it, depending on the order.
- The grabs stuck when this is deployed are not told one by one (they became stuck before it): their units are given to the scheduled search, 30 units a pass.
- A relaunched unit has no limit: stuck torrents can pile up in the client, which only its user, or a cleanup rule, removes.
- A notification cannot carry a button that acts: a Discord webhook only sends. The message links to the title in sorraa when the address is set, and the relaunch is done from the Activity.

## Alternatives considered

- **Failing a stuck grab, with the blocklist and a new search** (as a failure the client reports): the torrent stops being followed and its release can never be taken again, where the user wants it kept for when it comes back.
- **Counting the 24 hours from the last data received** (`LastActivity`): steadier on a swarm that flips between stalled and downloading, but the user chose 24 hours stalled without a break.
- **A table of units whose limit is lifted**: the mark on the relaunched grab says the same, and goes with it when the grab is removed.
