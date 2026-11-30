# 0063. A grab is followed again only when nothing under way brings the same

- Status: Accepted
- Date: 2026-11-30
- Amends: ADR 0061

## Context

ADR 0061 refuses to follow a grab again while another is under way "for the same film, season or episode", and the code compared the units the two grabs were taken for. A season and its episodes are units of their own: a season pack and one of its episodes never compared equal, nor did an episode and a double that holds it, nor anything and a grab of the whole series. Both would have been downloaded.

Trying the action on the user's server on 2026-11-30 also showed that some of what ADR 0061 states is wrong:

- It says the 60 torrents were still in the client, most of them incomplete, with 1 088 GB left. Those figures are what the client said when sorraa stopped asking, on 2026-11-28, and say nothing of today. The one grab followed again was recorded at 85 % and was complete.
- It says that a grab followed again and dead in its client stalls, fails as any stalled grab does, and goes back on the blocklist. A stalled grab never fails by itself: only a failure its client reports does that, or its user.

## Decision

- **Two grabs of a version are for the same when their releases hold a film or an episode in common**, with the notion the searches already have of what is under way: the unit of the grab, what the name of its release holds, the season of an episode and the episodes of a season, and everything for a grab of the whole media.
- The rest of ADR 0061 stands. A failed import does not count as under way, as before.

## Consequences

- A season pack is not followed again while one of its episodes is under way, and the other way round. Two seasons, or two episodes, do not get in each other's way.
- Following a grab again replaces what the version holds when its import finds it better (ADR 0057), for a season as many files as it has episodes. The files replaced are in the trash until midnight. A choice made against the very file still held stands, and that file is replaced without a new comparison.
- A grab followed again whose swarm is dead stays stalled in the queue until its user gives up on it or forgets it.

## Alternatives considered

- **Comparing the units and the season of each**: it misses a double episode and a season pack found by the search of one episode, which the searches already see.
