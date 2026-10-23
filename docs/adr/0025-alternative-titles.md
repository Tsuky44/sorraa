# 0025. Alternative titles

- Status: Accepted
- Date: 2026-10-23

## Context

A search asked for "The Simpsons" and every release the indexer offered, such as `Les.Simpson.1989.S37.MULTI.VFF.1080p…`, was rejected as being for another title: the decision engine compared the name of a release only with the title and the original title of the media. Releases are named in the language of the country that makes them, so a title kept in one language is refused in the others (EF-13, EF-10).

## Decision

- **A media keeps the other names its title goes by**, read from TMDb with the title itself (`append_to_response=alternative_titles,translations`): the alternative titles and every translated name. They are stored as a JSON array in `media.alternative_titles` (migration 0026), without those that read like the title, the original title or each other once punctuation, accents and case are set aside, and at most 100.
- **Every place that recognises a release by its title uses them**: the decision engine (`Wanted.Titles`) and the library index that reads the feeds (`MediaTitle.AlternativeTitles`).
- **The periodic refresh keeps them current**, and the migration makes every media due for a refresh, so the titles of an existing library fill in on their own.

## Consequences

- A title shared by two media in different languages still matches only one when nothing else tells which (the year, the kind): the index returns no match rather than guess.
- A library that has not yet refreshed keeps the old behaviour until it has.

## Alternatives considered

- Asking TMDb at each search: slower, and the feeds need the titles of the whole library at once.
- Matching on the indexer's own ids: not every indexer returns them, and a release name is all a feed gives.
