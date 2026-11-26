# 0048. The state of a title on its poster, and whether a series ended

- Status: Accepted
- Date: 2026-11-26
- Builds on 0040 (library browsing: summaries, filters and saved filters) and
  0044 (a library that shows at once: the light items of the listing, the
  revision of the library, windowed lists).

## Context

The library shows a poster per title with a thin progress bar. The user wants
to tell at a glance which titles are empty (nothing on disk, sorraa waits for
a release), partial (part of what came out) and complete (everything that
came out), without the other cases (a download under way, not monitored, not
out yet, below the cutoff of the profile) blurring those three. And a series
that is over, with no new episode to expect, should say so apart from
"complete": a complete series that goes on will be incomplete again next
week, an ended one will not.

The summary of ADR 0040 already gives what the three states need (films and
episodes out, those held, below the cutoff, next release), and the queue
(`GET /grabs?active=true`) gives what is downloading. Nothing in sorraa says
whether a series goes on: TMDb sends it (`status` in the details of a
series, read at each refresh), and the connector dropped it. "No next
episode announced" is not a stand-in: a series between two seasons has none.

## Decision

- **The state of a title is read in the browser from its summary**, by one
  rule (`titleState` in `web/src/library.ts`): nothing out yet is *upcoming*,
  nothing held of what is out is *empty*, part of it *partial*, all of it
  *complete*. It is the rule of the progress bar and of the states of
  ADR 0040, and it needs no field of its own: the summary every item of the
  listing carries (`LibraryItem.summary`, ADR 0044) is enough.
- **Each state has a colour, a shape and a bar**, so that hue is never the
  only sign: complete is a check on `--success`, partial the count held/out
  on `--warning`, empty a magnifier (sorraa is searching) on `--danger`;
  the bar at the foot of the poster takes the same colour. The neighbouring
  cases add a mark without changing those colours: a download under way is a
  second chip, an arrow on `--info`; a title not out yet a neutral chip with
  its date; a title not monitored fades to grey; a title held below the
  cutoff gets an arrow up in its chip, off by default since most of a
  library is (370 titles of 653 on the user's), and turned on in the display
  options. The same chip and bar appear in the table (an "État" column) and
  the compact view, and a legend at the foot of the library says what each
  sign means.
- **A series has a status: continuing, ended or canceled**
  (`core.SeriesStatus`, empty for a film and while the source has not said).
  The TMDb connector reads it from the details it already fetches: "Ended" is
  ended, "Canceled" (or "Cancelled") canceled, any other status the series
  goes on, none unknown. Only "Ended" is confirmed by TMDb's reference (its
  example and a recorded response); the other spellings are matched without
  case, and an unknown one counts as going on, the safe reading.
- **Kept in `media.series_status`** (migration 0047), written when a series
  is added and at each refresh; a status that changed is a
  `details_updated` change, which is what makes the refresh store it. A
  series already in the library gets its status at its next periodic
  refresh, within twelve hours.
- **Exposed as `Media.seriesStatus` and `LibraryItem.seriesStatus`**,
  absent when not known; the change is additive. The listing reads it with
  the summaries (`core.MediaSummary.SeriesStatus`); a status that changes is
  a write to `media`, which moves the revision of the library (ADR 0044),
  so the kept listing is read again. The poster shows "Ended" or "Canceled" with a flag in its top
  left corner, apart from the check of a complete title, and the table and
  the compact view can show it as a fact ("Série").

## Consequences

- An ended and complete series is a closed collection: complete chip and
  "Ended" flag; an ended series with holes keeps its partial chip, since
  what is missing will not come from new episodes.
- Downloads are matched to posters by `mediaId` from the queue the menu
  already reads every few seconds, in the same cache, so the library adds
  no new read of the server; a title with several downloads shows one chip.
- The windowed lists keep one height per row: the chips and the flag lie
  over the poster, and the flag of a series stays on the line of its title
  in the table and the compact view.
- The series status is not a filter or a sort of the library yet; it would
  be one field and one case in `core.LibraryCriteria.Keep`.
- A series TMDb moves from ended to returning (a revival) is continuing
  again at its next refresh.

## Alternatives considered

- **The state computed on the server, as a field of the summary.** The rule
  is three comparisons on numbers the summary already has; a field would
  only repeat them in every item of the listing.
- **"Ended" guessed from the absence of a next release.** Wrong for every
  series between two seasons, which is most of them most of the year.
- **Ended shown as a fourth colour.** It would compete with the three
  states; it is a property of the series, not of what the library holds,
  and is shown as a label beside them.
