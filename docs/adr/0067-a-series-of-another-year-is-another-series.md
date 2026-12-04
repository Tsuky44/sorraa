# 0067. A series of another year is another series

- Status: Accepted
- Date: 2026-12-05

## Context

The library holds One Piece (1999), the anime. On 2026-11-30 the scheduled search of its first season took `One.Piece.2023.S01E08.MULTI.VFF.2160p.WEB...-HiggsBoson`, an episode of the live-action series of 2023, and imported it as episode 8 of the anime. The year of a release was compared to the year of its title only for a film: a series name was taken to say its season and episode, enough to tell it. It is not when two series go by one title, and a release then names the series by the year it began, as the library names it.

## Decision

- **A release whose year is more than one year from the year of the series is for another series**: the search rejects it as `wrong_year`, and the feeds do not match it to the series. A release that gives no year still goes, as before.
- **The numbers an indexer gives outweigh the year for a series**: a release the indexer numbers as the wanted series (TVDB, TMDb, IMDb) is not rejected for its year. A film keeps the stricter rule, the year deciding whatever the numbers.
- The tolerance is the one of the films, one year either way: the first episode of a series may air at the end of a year in one country and the start of the next in another.

## Consequences

- A release of a series named with a wrong year (a season's year rather than the first one) is passed over. The parser reads a year only where it closes the title before the episode marker, where the first year of the series stands.
- A release of the other series that gives no year (`One.Piece.S01E08...`) is still taken for the anime. Telling them apart would mean rejecting every release of the anime that gives no year, as `year_unknown` does for films; not done here.
- What was wrongly taken before stays in the library: its user removes it.
