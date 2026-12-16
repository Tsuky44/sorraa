# 0072. A season pack counts the episodes it brings, and the scheduled search asks for it

- Status: Accepted
- Date: 2026-12-16
- Amends 0024 (season pack upgrades). Builds on 0055 (missing before upgrades), 0057 (an import does not replace a file by a lesser one).

## Context

On 2026-12-16 the user's library held, of JoJo's Bizarre Adventure, episode 1 of season 1 alone (25 missing) and nothing of season 5 (38 missing). Both seasons were on the tracker as packs, and nothing came of it for days:

- **The scheduled search looked for each episode by itself.** Season 5 was asked for 38 times a day, episode by episode (`S05E03`), and a tracker answers such a search with the releases of that episode only: the pack of the season never came back. Only the search of a media at its addition asks for a whole season, and only when none of its episodes is held.
- **A season pack was weighed only against the episodes held.** For season 1, the pack improved episode 1 and brought the 25 others, yet the threshold of ADR 0024 (`packUpgradeMinEpisodes`, 2) counted the episode improved alone: "improves 1 of the held episodes, the profile asks for 2". The same pack, searched for one of the missing episodes, would have been accepted.

The user took both packs by hand.

## Decision

- **A season pack is weighed by the episodes it brings**: those it improves among the episodes held, and the episodes of the season the version wants and lacks (`Target.MissingEpisodes`: monitored, out, held by no file). It is taken when they reach `packUpgradeMinEpisodes`; the rejection `pack_not_enough_upgrades` keeps its code and its values, and says now that it counts both. A lost wanted language still keeps the pack out, as before.
- **The decision lists the missing episodes a pack brings** (`missingEpisodes`, beside the verdicts of the held ones), so the interactive search says it.
- **The scheduled search asks for a season when at least two of its episodes are missing** (`ActiveTarget.Season`): monitored, out, not held, nothing under way for the season or its episodes. Specials and a season that the chosen order spreads over several (ADR 0070) are left to their episodes. The season is looked for before its episodes and has its own wait (1 h, 6 h, 24 h, then daily); its episodes keep theirs and are looked for as before.
- **From the search of a season, the scheduled search takes only a pack of that season.** An episode release found there is weighed without the file held for it; the search of the episode takes it.

## Consequences

- A season mostly held with two episodes missing can bring a whole pack to the download client for those two: the import places them and leaves out the files that are not better (ADR 0057). A profile that wants fewer such downloads raises `packUpgradeMinEpisodes`.
- One more search per season with missing episodes, at the pace of its own misses: at most once a day once it has failed three times.
- The feeds weigh a pack the same way: a pack that fills a season that holds one episode is now taken from a feed too.

## Alternatives considered

- **Taking any pack that brings one missing episode, whatever the threshold**: a season of 26 episodes missing one would fetch the whole pack each time; the threshold is the profile's say on that.
- **Searching the season only when all its episodes are missing**, as the search at the addition does: season 1 above, one episode held, would still never be asked for.
- **Taking the best release of a season search whatever it is**: an episode release in it is not weighed against the file held for that episode, and could replace a better one.
