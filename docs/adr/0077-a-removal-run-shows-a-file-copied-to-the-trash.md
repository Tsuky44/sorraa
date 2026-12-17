# 0077. A removal run shows a file copied to the trash

- Status: Accepted
- Date: 2026-12-17
- Builds on 0058 (a file whose disk is full is copied to the trash) and 0075 (a removal of tidy findings run in the background).

## Context

A root folder spread over several disks that answer as one keeps a file on its disk when it is renamed. When that disk is full, the trash copies the file to a disk with room and removes the original (ADR 0058). That copy takes as long as the file is large: a removal of 21 items took 7 min 27 s on the user's server, from under a second for a file moved to more than 5 minutes for one copied while an import wrote to the same disks. The window of the run (ADR 0075) showed only the path of the item under way, so the user could not tell a slow disk from a stuck run.

## Decision

- **The trash tells how far a copy has come.** `Files.TrashWatched` is `Trash` with a `CopyWatch`, told nothing when the file is moved and, when it is copied, what is written out of the size of the file, then that it is being flushed. `CopyProgress` carries the size of the whole file when the copy knows it. The other callers of `Trash` are unchanged.
- **A removal run keeps the time of each item and the copy under way.** The item under way has the time it began and, while it is copied, its copy. Each item gone through keeps how long it took and whether it was copied; the run counts the files copied.
- **The API says it**: `LibraryTidyDeletionRun` gains `currentDurationMs`, `copy` (`TrashCopy`: written, size, flushing) and `copied`; `LibraryTidyDeletionEntry` gains `durationMs` and `copied`. Nothing is removed.
- **The window shows it**: the time the item under way has taken, and while it is copied a line and a bar of the copy, which say the disk of the file is full; each item of the log says how long it took and whether it was copied; a tile counts the files copied, and the outcome says how many there were.

## Consequences

- A slow removal says why: a disk that is full, and how far the copy of the file has come.
- What frees the disk is still the user's to do; sorraa does not choose another disk itself.
- The summary sent to a person (ADR 0076) does not tell the copies.
