# 0074. A rename run can be stopped

- Status: Accepted
- Date: 2026-12-16

## Context

ADR 0073 runs a library rename in the background and shows how far it has come. A run of thousands of files can take long on a slow share, and the user wants to stop one that runs without stopping the service.

## Decision

- `POST /library/rename-runs/{renameRunId}/stop` asks the run to stop and answers `202` with it at once, `stopping` set. Only the latest run can be named; another id is `404 rename_run_not_found`. A run that has ended is answered as it is, so a click that comes too late is not an error.
- **The file being renamed is finished.** Its move on the disk, its new path in the library and the folders it leaves empty are done with a context nothing cancels; the stop is looked at only between two files. A file is never left moved on the disk and not in the library.
- **The run then ends as `stopped`**, a new value of the status. Stopped while renaming, it keeps its report: the files renamed are `renamed`, those left `ready`, and the media whose files moved get their `renamed` event as after a whole run. Stopped while reading or checking, it has no report and nothing was renamed.
- The page shows a Stop button on the progress of a running run, then what was renamed and that a new check resumes with the files left.

## Consequences

- Resuming is a new check and a new run: the files already renamed are then unchanged and only those left are proposed.
- A run stopped while checking stops at once; one stopped while reading finishes the media being read.

## Alternatives considered

- **`DELETE` on the run**: the run is not removed, it stays the latest with its report.
- **Stopping at once, in the middle of a file**: a file moved on the disk and not in the library, which the next check would call missing.
- **Joining a pause and a resume**: the plan of a paused run goes stale with the disk; a new check costs little.
