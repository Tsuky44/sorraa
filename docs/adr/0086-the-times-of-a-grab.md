# 0086. The activity says how long each part of a grab took

- Status: Accepted
- Date: 2026-12-23
- Builds on 0054 (where a grab stands), 0062 (three messages per grab) and 0064 (the time of a download).

## Context

The messages on Discord say how long a download, an import and the whole took, and MediaHub shows the wait, the download, the import and the total of what it asked for. The activity of sorraa only said when a release was taken and since when it was in its state. The user asked for the same times there, for what is over and for what is under way.

## Decision

- **Two more moments are kept on a grab**, beside `grabbed_at`, `downloaded_at` and `status_since`:
  - `requested_at`, written when the release is taken: when what it brings was asked for, by a request nothing had served, read as for `Disponible en` (`core.AskedAt`). Nothing when it improves a file held: nobody was waiting for it.
  - `import_started_at`, when the import begins to place files. An import that goes on after a restart keeps its start; one asked for again has a new one.
- **The API gives the moments** (`requestedAt`, `downloadedAt`, `importStartedAt`), not the times: a client counts what is under way itself.
- **The interface counts the times**: wait, download, wait for the import (from one minute), import, and the total once it is over. What is under way is counted live. A part whose ends are not known is left out, and a download and an import that cannot be told apart are given together.
- **A migration reads the history** for the grabs already there: the start of their import, and the request they answered.

## Consequences

- The grabs downloaded before 2026-11-30 have no time of their own for the download (ADR 0064): one time for both.
- The migration reads the seasons in the aired order: the wait of a grab made before, in a series numbered in another order (ADR 0070), may be missing.
- MediaHub already reads `downloadedAt` when it is given, and can now say the download and the import apart.

## Alternatives considered

- **Reading the request when the activity is listed**: several reads per row, and a request deleted since would take its time away.
- **Giving durations in the API**: wrong as soon as they are read for what is under way.
