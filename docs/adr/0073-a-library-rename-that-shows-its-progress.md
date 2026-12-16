# 0073. A library rename that shows its progress

- Status: Accepted
- Date: 2026-12-16

## Context

The bulk rename of ADR 0037 runs inside `POST /library/renames`: the request reads the whole library, checks every new name on the disk, then renames the files one by one, and answers only once all is done. On the user's server, 3,772 files out of 10,588 were ready to rename; the page showed "Renaming…" and nothing else for as long as it took, with no way to know which file was being renamed, how many were done, or how long was left. Leaving the page lost the result, and a request that long can be cut by a proxy. A cut request also cancelled its context, so every file left would have failed one after the other.

## Decision

- **A rename runs in the background**, as the tidy scan of ADR 0051 does. `POST /library/rename-runs` takes the body of `POST /library/renames`, starts the run and answers `202` at once; `GET /library/rename-runs/latest` returns the run started last since the service started. Without `apply` the run previews, with it it renames.
- **One run at a time.** A run asked for while another runs is refused with `409 rename_running`, instead of being joined as a tidy scan is: two different selections of files must not be taken for one another.
- **What a run says.** Its status (`running`, `done`, `failed`) and step (`library` reads the files and works out their names, `check` looks for what is in the way of each, `rename` renames them); how much of the step is done out of how much, and when the step began; the files renamed and failed; the file being renamed, with where it is and where it goes; the last 100 files renamed or failed, the latest first, each with its outcome and, for a failure, its reason; once done, the report of ADR 0037. The page reads it every second while it runs and shows the share of the step, the time left at the pace of the step, the file being renamed and the files done.
- **The time left is worked out by the page** from the times of the server alone (`durationMs`, `startedAt`, `stepStartedAt`), so a browser whose clock is off still reads it right.
- **The run is kept in memory**, not in the database, and stops with the service after the file being renamed; the service waits for it before closing the database. A run, like a request, renames nothing more once its context is done: the files left stay ready instead of failing.
- `POST /library/renames` is kept as it is, for the clients that want the report in the answer.

## Consequences

- The page shows a rename where it is, and shows it again when it is opened while one runs or after one ended.
- A restart forgets the latest run; its renames are in the history of each media (ADR 0043).
- During a run, only the last 100 files are listed; the whole list is in the report once the run is done.

## Alternatives considered

- **Server-sent events for the progress**: a second way of talking to the interface, for a screen where reading the state every second is enough (as ADR 0051 found).
- **The run as a job of the persisted queue (ADR 0013)**: a rename interrupted by a restart would go on with no one watching, from a plan made before the restart.
- **Listing every file done during the run**, with a cursor: thousands of lines a page reads again each second for what the report gives at the end.
- **Joining a run that runs**, as a tidy scan does: it would apply another selection than the one asked for.
