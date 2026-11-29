# 0058. A full disk is not the fault of a release, nor the end of an import

- Status: Accepted
- Date: 2026-11-29

## Context

The user's server keeps its library and its downloads on a pool of disks that answers as one folder (Unraid): the free space the pool reports, 4.9 TB on 2026-11-29, is the sum of its disks, and a file stays on the disk it was created on. One disk of the pool was full, 20 kB free out of 17 TB.

Two things followed, neither of them the user's doing.

- **Four upgrades failed with "no space left on device"**, then succeeded a minute later. Sending the replaced file to the trash renames it, and the rename needs the folder of the trash on the disk of the file: the full one. The import had already placed the new file and recorded it (ADR 0016), so the failure left it half done: the job tried again, found the new file held, had nothing left to send to the trash, and wrote "replaced" in the history with the same file on both sides. The file it replaced stayed in the library, held by nothing.
- **86 releases went on the blocklist within 70 minutes**, each with its notification. qBittorrent stops a torrent it cannot write (state `error`); sorraa took that state for a failure of the release (EF-23): blocklist, another search, and the grab no longer followed, so that a torrent resumed once room was made would never have been imported.

## Decision

- **The trash copies a file its disk has no room to rename.** When the rename answers that no space is left, the file is copied to the trash, where the pool puts it on a disk that has room, and the original is removed; the journal holds one `trash` operation either way, and a stop of the service between the copy and the removal is finished on restart. When no disk has room for the copy, the file stays where it is and the error is `core.ErrNotEnoughSpace`.
- **An import lets go of the replaced files before it records the new one, and undoes itself when one cannot leave.** The order is: place the new file, verify it, send the replaced files to the trash, record. A replaced file that cannot go to the trash undoes the placement (the new file goes to the trash, the files already sent there come back) and the library is as it was. For want of room this is an outcome, `no_room`, with the file named: not an error the job tries again. The new file is still placed before the old one leaves, so a media server never sees the title without a file.
- **An error of the download client on a torrent is not a failure of its release.** qBittorrent's `error` is reported as a paused download with the client detail `error` (ADR 0054): nothing is blocklisted, nothing is searched again, and the grab is followed on, so it is imported when the torrent is resumed and completes. `missingFiles` stays a failure: the download is gone. The user can still give up on such a grab by hand, which blocklists and searches again.
- **One problem of health says it, per client**: `downloads_stopped_on_error` (warning), with how many downloads the client stopped and a few of their names. It is told once like any problem of health (ADR 0024), where each failed download was told on its own.

## Consequences

- Trashing a large file from a full disk takes the time of its copy, and that much room on another disk until the trash is emptied at midnight (ADR 0031); the full disk gets its room back at once.
- An upgrade whose replaced file cannot leave copies the new file for nothing before it fails. Checking first is not possible: a pool does not say which disk a file is on, nor what that disk has free.
- A torrent stopped on an error that nobody resumes stays in the queue as paused, where a failed one left it: the health problem is what says so.
- The grabs that failed on `error` before this decision stay failed, their releases on the blocklist until they are taken off it.

## Alternatives considered

- **Sending the replaced file to the trash before the new one is placed**: fails at once and costs no copy, but the title has no file for as long as the copy of the new one lasts, on every upgrade.
- **Keeping the import and leaving the replaced file where it is**: nothing is lost, but the library holds two files of the title and the history says a replacement that did not happen.
- **Asking qBittorrent for its free space to tell a full disk from another error**: its figure is the same sum of the pool, and an error of the client is the client's whatever its cause.
- **A status of its own for a download stopped on an error**: one more status for every client of the API to know, where "paused, and here is why" says the same.
