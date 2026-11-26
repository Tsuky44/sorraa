# 0044. A library that shows at once

- Status: Accepted
- Date: 2026-11-26

## Context

NF-01 asks for a library of 10 000 media listed in under 2 seconds, and the
user wants it to feel instant: on arrival, on return from a media and while
scrolling. Measured on a copy of a real library (653 titles, 14 916 units,
8 816 files) and on the live instance it came from:

- `GET /media` summarises the whole library on every page (ADR 0040):
  39 ms on a desktop, 0.5 to 7.6 s on the live server, where reading one
  media takes 25 ms.
- A page of 100 titles weighs 1.1 to 2.4 MB, since each media comes with
  every unit and every file, and costs 80 to 107 ms locally, 4.5 to 20 s
  live. The library page shows none of the units and files.
- Nothing is compressed and the 893 kB of script and style are fetched
  again on every visit.
- A new visit waits for the server before it shows anything; a return
  after scrolling the whole library renders 653 cards (200 to 255 ms) and
  fetches the 7 pages again (5.9 MB).

## Decision

- **`GET /library/items`**: the listing of the library, with the criteria,
  sort and cursor of `GET /media`, one `LibraryItem` per media: its own
  fields, its versions and its summary, without units and files. Pages of
  up to 500. `GET /media` is unchanged for the clients that read units and
  files (MediaHub). A page of 100 weighs about 110 kB.
- **The summaries are kept in memory.** Migration 0044 adds
  `library_revision`, one row whose number triggers move on every insert,
  update and delete of `media`, `units`, `versions`, `media_files` and the
  quality profile tables, the tables a summary is read from. The library
  keeps the summaries, profiles applied, for a revision and a day (units
  are counted out against the date); a request reads the revision, and only
  when it moved, or the day changed, does it summarise again, once for all
  the requests waiting. A page of `GET /library/items` is then built from
  memory alone; `GET /media` still reads its media in full.
- **Conditional and compressed responses.** `GET /library/items` answers
  with a weak `ETag`, a digest of the page, and `304 Not Modified` when the
  client already has it, so that refreshing an unchanged page sends no
  body. Every response whose type is text, JSON or script is compressed
  with gzip when the client accepts it (package `internal/compress`, around
  the whole server). The files of the interface under `/assets/`, whose
  names carry a digest of their content, are kept by the browser for good.
- **The interface shows the last list at once.** The last lists shown, up
  to four criteria and sort combinations, are kept in the browser's
  storage: the last one with its first pages up to 1 000 media, the others
  with their first page. A kept list is shown as soon as the page opens and
  refreshed behind; all are forgotten at sign-out. The lists stay in memory
  30 minutes. The first page brings 100 media, enough to fill the screen,
  and the rest of the library follows in pages of 500 without waiting for
  the scroll. Only the rows in view, and four above and below, are
  rendered; the room of the others is kept by padding, from a row height
  measured in fractions of pixels and remembered for the next visit.

## Consequences

- The first request after a change still summarises the whole library;
  the following ones cost a read of one row plus work in memory.
- A write path that forgets the library cannot leave a summary stale: the
  triggers are in the database, whatever writes. A bulk change moves the
  revision once per row, which costs a write of one row each time. A
  migration that rebuilds one of these tables must create its triggers
  again; a test of the store fails until it does.
- Rows of the poster grid, the table and the compact list keep a constant
  height, which the windowed rendering relies on: the facts under a poster
  always take two lines, the facts of the compact list one line and its
  overview two, a title of the table one line.
  Find-in-page sees the rendered rows only; the search field of the page
  searches the whole library.
- Titles of the library stay in the browser's storage between visits, as
  the display preferences already do, until sign-out.

## Alternatives considered

- **A light mode of `GET /media`.** `units` is required in `Media`: leaving
  it empty would tell a client the media has none.
- **Counting writes in the store's code.** No schema change, but every
  write path of the library would have to remember to count, and one that
  does not leaves the listing stale until the next.
- **`PRAGMA data_version`.** It moves with any write, and the queue, the
  grabs and the history write all the time.
- **Thumbnails of the posters.** Posters are already fetched at width 342,
  lazily, and kept by the browser for good: only a very first visit would
  gain.
- **A virtualisation library.** One more dependency for a window over rows
  of constant height, which takes a few dozen lines.
