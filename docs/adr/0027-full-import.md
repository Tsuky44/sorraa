# 0027. Full import

- Status: Accepted
- Date: 2026-10-27

## Context

A library that was built by other tools holds far more on disk than sorraa knows of: on the user's server, 57 series and 40 films were in the library while the root folders held some 66 series and 178 films, and the health check counted 732 videos that belong to no media (EF-32). The rescan of the library (`POST /library/rescans`) only compared the titles it had with the disk, and it missed even some of those:

- it stopped at the first folder whose name matched a media, so a second folder of the same title ("The Simpsons" beside "Les Simpson (1989)") was never looked into;
- it recognised a folder only by the titles the media keeps, so a folder named by another title of it was left out;
- it read a series by another episode group only when the series held no file at all, so a series whose later seasons the source runs as one season kept them unrecognised;
- when it found a folder and took nothing from it, it said nothing, and why could not be learned without reading the disk.

Bringing every other folder in through the import screen, one at a time, is what the user asked to be spared: a button that imports everything.

## Decision

- **The rescan takes every folder of a media**: those whose name is one of its titles or carries its TMDb id, and those it already holds files in.
- **A full import is the rescan with `addTitles`.** Every folder of a root folder that no media claims after that is identified as the import screen identifies it (a TMDb search ranked by `core.RankTitles`), as the kind the root folder is the default for, or as both kinds when it is the default for none or both:
  - when the title found first is in the library, the folder is that media's, and its files are linked;
  - when it is not, the title is added with that folder's files, unmonitored (`none`), as the import screen does by default, when the identification is safe enough: exact, or with the year the name gives, or the only title found. The report says which ones were not exact, so they can be checked;
  - otherwise the folder is left for the import screen and listed with the title thought most likely.
  A media is only removed for want of a folder once the folders have been identified: a folder named by another title of a media keeps it.
- **A series may switch to another episode group while holding files**, when that group recognises more files of its folders and reads every file it holds as the episode it holds: what the library knows is never renumbered.
- **The rescan says what it could not take**: for each folder of a media, how many videos matched no unit, a few of them, or the error that kept the folder from being read.
- **The preview stays free of writes** but not of network: it searches TMDb for each unclaimed folder (four at a time), and the titles to be added are fetched only when applied.

## Consequences

- A full import of a large library is one long request: no timeout cuts the HTTP server's writes, and the interface waits for its answer.
- Two folders found to be the same new title make one media, the second folder's files completing it.
- A title added by guess can be wrong; it is unmonitored, so nothing is downloaded for it until the user looks.

## Alternatives considered

- A background task with its report stored: the rescan is already synchronous, and its preview must be read before anything is applied.
- Adding only exact matches: on the user's library a quarter of the films, named in English while TMDb gives them in French, would be left to the import screen one by one.
