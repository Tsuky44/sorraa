# 0049. The summaries of the library follow it media by media

- Status: Accepted
- Date: 2026-11-27

## Context

ADR 0044 keeps the summaries of the library in memory for one revision of
it: any change of what they read moves the revision, and the next listing
summarises the whole library again. On the live instance that read costs 4
to 7 s, against 20 to 40 ms on a desktop, and after the upgrade that
brought ffprobe (ADR 0046) the library took 30 s to a minute to show:

- The probe pass writes the tracks of the 8 816 files one by one. Every
  write moved the revision, though most only fill `media_info`, which no
  summary reads, so every listing during the hours of the pass summarised
  the whole library again.
- A refresh of the metadata writes `refreshed_at` on every media and the
  same titles and dates on every unit; the monitoring of an episode is no
  part of a summary either. Each moved the revision all the same.
- The requests of one page (the page, its count, the next page) waited on
  each other behind the lock of the cache, each finding a new revision.
- After a start, the first listing always paid for the whole read.

## Decision

- **Only what the summaries read moves the revision.** The update triggers
  of `media`, `units`, `versions` and `media_files` (migration 0048) fire
  only when a column the summary reads changes value. A probe that reads
  the same languages, a refresh that finds nothing new, the monitoring of
  an episode move nothing.
- **A change is recorded with its media.** The triggers also write, in
  `library_changes`, the media they were about under the revision they
  brought. `Store.MediaSummariesSince` returns the media changed since a
  revision and their summaries, read by the same queries as the whole
  library, narrowed to those media. A change of the quality profiles is
  recorded under media 0: every media is read again.
- **The cache reads only what changed.** On a new revision of the same day,
  the summaries of the media changed are read, weighed against the
  profiles kept with the cache, and merged in; a removed media leaves.
  The whole library is read again only for a new day (what is out depends
  on it), a change of the profiles, or an empty cache.
- **The cache is filled at start.** `Library.Warm` runs as the service
  starts, so that the first listing is read from memory.
- The triggers record a change with a `DELETE` then an `INSERT`: a statement
  with `ON CONFLICT` that fires a trigger imposes its own conflict handling
  on the trigger, which turned an `INSERT OR REPLACE` into a failure inside
  the upsert of an imported file.

## Consequences

- Measured on a library of the size of the live one (653 media, 8 800
  files): a page after a probe that changes no summary costs no read; after
  one file whose languages change, 2.5 ms instead of the whole read
  (20 to 32 ms); after 50 files, 7 ms.
- A column a summary comes to read must join the `WHEN` of its table's
  update trigger, in the same migration as the query that reads it;
  `TestLibraryRevisionMovesWithWhatTheSummariesRead` and
  `TestMediaSummariesSinceReadsWhatChanged` hold the rule.
- `library_changes` keeps one row per media ever changed: at most the size
  of the library.
