# 0040. Library browsing: summaries, filters, sorting and saved filters

- Status: Accepted
- Date: 2026-11-26

## Context

UI-03 asks for one library of films and series that can be filtered (kind,
state, quality, profile) and sorted, in a grid or a list. The user wants
more than that: filters on monitoring, root folder, size on disk, year,
original and audio language, date added and runtime, combinable and saved
under a name, and a choice of what each view shows (size, quality, profile,
root folder, progress, runtime...).

Most of these are not columns of `media`: the state comes from the release
dates of the units and the files the versions hold, "below the cutoff" from
the quality of each file against the profile of its version (a comparison
`core.QualityProfile.CutoffMet` makes in Go), the size from the files. A
library of 653 titles weighs 5.7 MB as `GET /media` returns it (every unit
and file of every title): the browser cannot load it all to filter it.

## Decision

- **A summary per media.** `core.MediaSummary` holds what a media is at a
  glance: its own columns, its versions (root folder, effective profile),
  counts of its films and episodes (specials aside) released and held, the
  next and last release dates, its distinct files and their size, the
  qualities it holds (units per quality, best first), the audio languages of
  its files and how many units hold a file below the cutoff of their
  profile. The store reads the summaries of the whole library in five
  grouped queries (`queries/library.sql`), counting released units against
  a date the caller gives; `MediaSummary.WithProfiles` adds what depends on
  the profiles.
- **Filtering and sorting in the application, over all summaries.**
  `core.LibraryCriteria` keeps a summary or not (`Keep`): AND between
  criteria, OR between the values of one criterion; `core.LibrarySort`
  orders them, unknown values last, the title then the id breaking ties.
  `app.Library.Browse` loads every summary, keeps and sorts them, cuts the
  page after the cursor (the id of the last media of the previous page,
  placed again in the sorted list) and loads only the media of that page in
  full. This is a deliberate exception to "every list query is paginated":
  the read that feeds the computation covers the library; what is sent stays
  a page. The total of what the criteria keep comes with it.
- **`GET /media` gains the criteria, `sort`, `order`, `total` and a
  `summary` on each media**, all additive. Without `sort` the order stays
  the order of addition, so existing clients see no change.
- **Saved filters live on the server** (`/library-filters`, table
  `library_filters`): a name and the criteria, stored as JSON in a format of
  the store's own (`store.criteriaRecord`), so every device and API client
  sees the same list. Names are unique, whatever the case.
- **What a view shows is a preference of the device**, kept in the
  browser's storage: posters, table or compact list, the columns and their
  order, the facts under a poster. It is not shared with the server.

## Consequences

- Each page of the library costs five grouped reads of the whole library
  plus the full read of the page; at a few thousand titles this stays in
  milliseconds. A cache keyed on the last write is the next step if it
  grows.
- A filter on a computed state is exact (same rule as the media page and
  the progress bar), and new criteria are a field and a case in `Keep`.
- A cursor names a media: a client that changes the criteria or the sort
  starts again from the first page. A media removed between two pages makes
  its cursor unknown (400).

## Alternatives considered

- **Filtering in SQL.** The state needs release dates against today and the
  cutoff needs the order of a profile's qualities, kept in Go: the rule would
  be written twice. Sorting on computed values would not use an index
  either.
- **Loading the whole library in the browser.** 5.7 MB and over two seconds
  for 653 titles, growing with every episode.
- **Saved filters in the browser.** Simpler, but each browser would keep its
  own list and API clients could not use them.
