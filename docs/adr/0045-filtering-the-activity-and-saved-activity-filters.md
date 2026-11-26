# 0045. Filtering the activity, and saved activity filters

- Status: Accepted
- Date: 2026-11-26

## Context

The activity screen (queue, ended grabs, blocklist, history) and the
history of a media list what the API gives, the latest first, and stop at
200 rows. On the instance the user runs, one day of work left 9,922 events
(9,007 imports, 496 searches that found nothing, 274 grabs, 136 downloads
given up on in the same minute), 127 downloads in the queue (83 of them
stalled) and 148 ended grabs: what one looks for is past the 200 rows, and
`GET /events` and `GET /grabs` can only narrow to one media. EF-41 leaves
open "no filter by kind of event" and "200 events shown at most".

The library already answers the same need (ADR 0040): a search, shortcuts,
a filter panel, the criteria as chips, saved filters. The user chose, on
mock-ups, to give the activity the same model rather than a bar of
drop-down menus.

## Decision

- **The listings filter on the server.** `GET /events`, `GET /grabs` and
  `GET /blocked-releases` gain criteria, all additive: `q` (release, title
  of the media, message, indexer, download client; ASCII letters whatever
  their case, as SQLite's `lower` folds them), `mediaKind`, `indexer` and
  `downloadClient` (the names the row kept, so that a renamed or removed
  indexer is still found), `since`, `until` and `withinDays` (counted from
  the time of the call, the later bound winning, so that a saved filter
  keeps meaning "the last days"). The history adds `kind`, the grabs
  `status` and `ended` (the grabs no longer followed, the "ended" tab;
  `active` and `ended` together are refused). Every criterion is a
  parameter of the one paginated query of its table, so pages keep their
  cursor and their order; `core.ActivityCriteria` holds them and
  `core.ActivityScope` is what they keep at a given time.
- **Counts on the first page.** A page asked without a cursor carries
  `total`, what the criteria keep, and, for the history and the grabs, how
  many rows each kind or status would keep with the other criteria as they
  are: one grouped count over the same criteria, so that the shortcuts of
  the screen show their numbers without one request each. Later pages leave
  them out.
- **Lists as one text parameter.** A list criterion reaches its query as
  its values joined by the unit separator (U+001F), matched with `instr`:
  `sqlc.slice` mixes badly with the numbered parameters SQLite queries
  repeat, and the lists are short. The rows are read in the order of their
  id, as before; no index is added.
- **Saved filters per tab** live on the server (`/activity-filters`, table
  `activity_filters`, migration 0045): a tab, a name unique within it whatever the case, and
  criteria in a format of the store's own (`store.activityRecord`). A
  criterion the tab has no use for (a kind of event for the queue, a status
  or a download client for the blocklist) is refused.
- **The screen** keeps the criteria in the address, so a reload or a link
  shows the same rows; each tab has a search, shortcuts as segments with
  their counts (history: all, grabs, imports, failures, renames, removals;
  queue and ended: by status), the filter panel of the library and its
  chips, and loads the next page while scrolling. The history of a media
  has the same bar without saved filters and without the kind of media.
- **Bursts are folded by the screen.** Events that follow one another with
  the same kind in the same minute, five or more, show as one row that
  unfolds; ticking it ticks them all. It is a way of showing what was
  loaded, not a resource of the API.

## Consequences

- The first page of a listing costs one more grouped read over the rows its
  criteria keep, and a narrow criterion reads the table until it has a
  page: at tens of thousands of events this stays in milliseconds; a
  history of millions would want indexes per criterion, or a full-text one
  for the search.
- A search is a substring match: "kheops" does not find "Khéops", and a
  non-ASCII letter matches only in its own case.
- A cursor names a row: a client that changes the criteria starts again
  from the first page.
- "/" keeps opening the command palette everywhere (UI-04); the search of a
  tab has no shortcut of its own.

## Alternatives considered

- **A bar of drop-down menus with a count per value** (option A of the
  mock-ups): one click less, but a count query per menu and a model the
  library does not share.
- **Filtering in the browser.** The queue fits (at most 1,000 grabs), the
  history does not: 9,922 events for one day.
- **Reusing `library_filters` with a scope.** One table, but the criteria
  of the two screens have nothing in common and `/library-filters` would
  change meaning for its clients.
