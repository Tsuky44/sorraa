# 0033. Search indexers by external IDs, titles as the fallback

- Status: Accepted
- Date: 2026-11-20

## Context

A search asked every indexer for the text of the main title, with the year of a film. A title known abroad under another name, or one whose spelling differs at the indexer, brought nothing back, or brought back other titles. Newznab and Torznab indexers say in their capabilities (`t=caps`, the `supportedParams` of `movie-search` and `tv-search`) whether they accept the numbers of a title at IMDb, TMDb and TVDB (`imdbid`, `tmdbid`, `tvdbid`), and many of them state those numbers on each release they return (`newznab:attr` / `torznab:attr` named `imdb`, `imdbid`, `tmdbid`, `tvdbid`). The media of the library carry those numbers since migration 0035.

## Decision

- **A query carries the numbers and every title.** `core.ReleaseQuery` gains `IMDBID`, `TMDBID`, `TVDBID` and `OtherTexts` (the original title and the alternative ones, each with the year for a film).
- **The core decides the attempts.** `ReleaseQuery.Attempts(caps)` is pure: first one query by the numbers the indexer accepts for that kind of search, then one by text for the title, the original title and the alternative titles, at most `maxTextAttempts` texts. An indexer whose capabilities are unknown is asked by text only.
- **`app.Indexers` asks the attempts one after the other**, each call counted against the limits of the indexer like any other, and keeps the first that brings releases. A call the limits forbid ends the attempts: what was found until then is the answer. A failure ends them too and is reported.
- **Capabilities are kept in memory** for a day per indexer, filled when an indexer is tested and, otherwise, read at its first search. That `caps` call is not counted against the limits: indexers do not count it as a search, and counting it would make the search right after it wait out the minimum interval. A restart reads them again; nothing is stored, no migration is needed.
- **The connector writes the numbers as the protocol does**: `imdbid` without its `tt` for Newznab, with it for Torznab; it reads the numbers stated on each release into `core.Release`.
- **A number confirms a title.** When a release states a number the media has, and it is the same, the title is the wanted one whatever its name says (`Wanted`), and the feeds recognise the media by that number before its title (`LibraryIndex.Match`). A number that differs, or none, leaves the title to be read from the name as before: indexers mislabel too.

## Consequences

- A title is found by its number at most indexers in one call per indexer; the texts only cost calls where the number is not accepted or brings nothing.
- A search by text may make up to `1 + maxTextAttempts` calls to one indexer when nothing answers: the limits of the indexer still apply to each.
- The decision on a release does not depend on its name to recognise the title when the indexer states its number.

## Alternatives considered

- Storing the capabilities in the `indexers` table: a migration, and capabilities that go stale when the indexer changes, for a call that costs nothing.
- Sending every text to every indexer and merging the answers: as many calls as titles on every search, against daily limits, and many duplicates.
- Letting the connector make the attempts inside one `Search`: the extra calls would escape the limits counted by `app.Indexers`.
