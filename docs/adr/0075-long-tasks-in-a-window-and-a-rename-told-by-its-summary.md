# 0075. Long tasks in a window, and a rename of the library told by its summary

- Status: Accepted
- Date: 2026-12-16
- Builds on 0043 (notifications follow the history), 0051 (a tidy scan in the background), 0052 (what a tidy finding can be made of), 0053 (a message that follows its download), 0073 and 0074 (a rename run that shows its progress and can be stopped).

## Context

ADR 0073 showed a rename run inline, at the top of the page it was started from: the user found it poor, left behind when the page is left, and asked for a window with more in it. The tidy scan had the same inline block (ADR 0051), and the removal of tidy findings had nothing at all: `POST /library/tidy-deletions` answers once every item is removed, however long it takes.

A rename of the library writes one `renamed` event per title (ADR 0043). A person's service was told each one: a rename of 3 772 files was hundreds of messages, ten per connection every fifteen seconds, for hours. The user wants one message instead, with the films, series and episodes renamed, that follows the rename to its end.

## Decision

### A window and a pill for every long task

- **The rename run, the tidy scan and the removal of tidy findings are shown the same way**: a window, opened as the task starts, with its steps, a large share, a bar, how many items out of how many, the time it has run and the time left, its pace (files a second), tiles of what it did so far, the item it is on (for a rename, the old and the new name with the words that change marked), and a journal of the last hundred items done or failed that can show all, only those done or only those failed. A task that can be stopped has its Stop there (ADR 0074).
- **Closing the window leaves the task running**: it becomes a pill at the bottom of every screen, with its share and a bar, that opens the window again. A task that ended while it was watched keeps its pill, which says how it ended, until it is put away; one that ended before the page was opened is not shown. The page a task was started from keeps one line saying it runs, with the way to its window.
- **The end of a task is seen on every screen**: the lists it changed (the library, the health, the report of the scan, the trash) are read again whatever page is open.
- **A rename run counts what it renamed**: the films and the series a file of was renamed, and the episodes those files hold (`movies`, `series`, `episodes` of `LibraryRenameRun`, and `episodes` of a `LibraryRenameItem`). The contract grows by these fields.

### The removal of tidy findings runs in the background

- `POST /library/tidy-deletion-runs` takes what `POST /library/tidy-deletions` takes and answers `202` with the run at once; `GET /library/tidy-deletion-runs/latest` reads it, every second while it runs; `POST /library/tidy-deletion-runs/{tidyDeletionRunId}/stop` stops it after the item being removed. One run at a time: another is refused with `409 tidy_deletion_running`; a run unknown is `404 tidy_deletion_not_found`. Like a rename run, it lives in memory until the service stops, and stops with it.
- An item begun is finished whatever happens to the run, so that a file put in the trash is never left in the library. `POST /library/tidy-deletions` stays as it was.

### A rename of the library is told a person by its summary

- **The `renamed` events of a run over the whole library are marked bulk** in their detail. A person's service is not told them; a machine (the generic webhook connection and the webhooks) still is, file by file. A rename of one title, or of the file of a duplicate replaced (ADR 0052), is told as before.
- **A new event `library_renamed`** is written once such a run that renamed or failed a file is over, done or stopped, with what it came to: the files renamed and failed, the films, series and episodes, how long it took, the first titles that failed. It is about no media, so it is not in the history a person reads, and it is not a kind of event a webhook can be given. A connection is given it when it is given `renamed`: no new event to choose.
- **On a service that can change a message** (Discord, Telegram, ntfy with `live`, ADR 0053) the rename is one message: sent at the first pass of the delivery that sees the run rename files, changed at each pass the run moved (every fifteen seconds at most), with its share, a bar, the files out of the files, the time left and the tiles, then changed into the summary when `library_renamed` is delivered. Another service is told the summary alone. A run that ended is never followed again.
- **The message followed is remembered in memory**, per connection, not in the database: the run it follows is in memory too. Should the service restart between the end of a run and the delivery of its summary, the summary is a message of its own and the one that followed the run is left where it was.

## Consequences

- A rename of the library costs a person one message, changed at most every fifteen seconds while it runs, instead of one per title.
- The removal of findings no longer holds a request open; the page shows its outcome once the run ends.
- `GET /library/tidy-deletion-runs/latest` is read every second while a removal runs, on every screen, like the rename and the scan.
