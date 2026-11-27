# 0051. A tidy scan that shows its progress and runs on its own

- Status: Accepted
- Date: 2026-11-27

## Context

The tidy scan of ADR 0036 answered `POST /library/tidy-scans` only once it had walked every root folder. On the user's server the request ran for long with nothing to show but "Scanning…", and the result was lost when the page was left. Measured on a copy of the user's library (653 titles, 8,816 videos, 22,300 entries with the files a media server leaves), almost all the time went to the disk: the walk asked the size of every file, one system call each, one folder after the other. Through a FUSE mount (as Unraid's `/mnt/user` is) that took 63 s, against 0.1 s for reading the library and 0.04 s for classifying. The user also wants the scan to run by itself, every day or every week.

## Decision

- **The scan runs in the background.** `POST /library/tidy-scans` starts it, or joins the one that runs, and answers `202` with the scan at once. `GET /library/tidy-scans/latest` returns the scan started last since the service started: status (`running`, `done`, `failed`), step (`library`, `folders`, `classify`), the media read, for each root folder how many of the entries it holds directly (mostly title folders) are read out of how many and the files seen, a folder being read, what was found so far and its size, and once done the report of ADR 0036. The page reads it every second while it runs, and reads it again when it is opened, so leaving and coming back shows the scan where it is. The scan stops with the service, which waits for it before closing the database.
- **The latest scan is kept in memory**, not in the database. What a deletion removes is taken out of its report, so the report read again says what is left. A restart forgets it; the next scan, by hand or by the schedule, brings a new one.
- **A size is read only when it is needed.** A video the library holds has its size in the database; a file that is not a video only counts for a folder that holds no video, and is weighed once that is known. Only the videos the library does not hold are sized on the way. On the copy of the library, 21,000 size requests become about 130.
- **Title folders are read four at a time.** That hides most of the wait of a slow share (59 s with one, 17 s with two, 11 s with four, 9 s with eight, sizes included) while leaving the disks to the download client running on the same machine. Each title folder is classified as soon as it is read; what needs a whole root folder (which of two unknown copies of a film is kept) comes after.
- **The schedule** is a setting, `GET` and `PUT /library/tidy-schedule` with `every` among `never` (the default), `day`, `week`. A periodic job looks at it every hour and starts a scan once the period has passed since the last scan ended, whoever started it. The end of the last scan is kept in the settings, so a restart does not bring the next one forward. A scheduled scan only finds: nothing is deleted without being asked.
- Nothing is hashed and no file is opened: the name, the place and the size are enough (ADR 0036).

## Consequences

- On the copy of the library, a scan through a FUSE mount takes 1.1 to 1.3 s instead of 63 s, on a native disk 0.12 s instead of 0.2 s, with the same findings.
- `POST /library/tidy-scans` no longer returns the report: a client reads it from `GET /library/tidy-scans/latest`.
- The library is still read media by media, a few queries each. It is a tenth of a second here; a grouped read is left for when it matters.

## Alternatives considered

- **Keeping the scan inside the request and adding a progress route beside it**: a long request is cut by a proxy, and leaving the page still loses the result.
- **Running the scan as a job of the persisted queue (ADR 0013)**: a scan interrupted by a restart would run again on start with no one waiting for it, and the queue keeps no state a page could read.
- **Server-sent events for the progress**: a second way of talking to the interface for one screen, where reading the state every second is enough.
- **Keeping the report in the database**: a report is only worth what the disk still holds, and a new scan takes seconds.
