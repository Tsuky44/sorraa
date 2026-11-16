# 0031. Removals delete for good, and the trash empties at midnight

- Status: Accepted
- Date: 2026-11-13
- Amends: 0016, 0022

## Context

MediaHub's storage manager removes a title to free room on the disk. With sorraa as the manager, `DELETE /media/{id}?deleteFiles=true` sent the files to `.sorraa-trash`: nothing was freed, and the trash grew without end since nothing ever emptied it. MediaHub worked around it by asking sorraa to forget the title without its files and letting Onyx delete them, which fails as soon as Onyx sees the library read-only (a `:ro` mount): the title was gone from sorraa and its files stayed on the disk, followed by no one.

## Decision

- **A removal with `deleteFiles` deletes for good** (`fileops.Files.Delete`), media or season: each file goes, then each folder above it, root folder excluded, that no longer holds a video (artwork, `.nfo`, subtitles). A file already gone is only forgotten. The deletion is not journaled: an unlink is whole or not done, there is nothing for `Recover` to settle.
- **The trash stays for upgrades** (EF-33): the file an import replaces still goes there, and comes back if the new one does not hold (ADR 0016).
- **The trash empties each day at midnight**, local time of the service: a job of the queue (`trash.empty`, `jobs.Runner.Daily`, not run at start) deletes, in the trash of every root folder, the day folders before the current day, and the trash folder once empty. The day under way stays, so that an import running across midnight can still restore what it replaced. Day folders are now named by the local date so that "the day" means the same thing to both. A folder put in the trash by hand, whose name is not a day, is left alone.
- **A person can empty it at once**: `GET /trash` says what the trash of the root folders holds, `DELETE /trash` empties all of it, the day under way included, and says what that freed. Settings → Import and naming shows it with a "Empty the trash" button and a confirmation.

## Consequences

- Removing a title frees its room at once; a wrong click can no longer be undone from sorraa (EF-35's choice is now: keep the files, or delete them for good).
- A replaced file can be recovered by hand until the next midnight, no longer.
- MediaHub asks sorraa to remove with the files; Onyx then only cleans what is left (its catalogue, a folder sorraa did not see).

## Alternatives considered

- Keeping the trash for removals and emptying it at midnight: the room still comes back only the next day, and the storage manager is used precisely when the disk is full.
- Emptying the whole trash at midnight, day under way included: an import running at that moment could lose the file it was replacing.
