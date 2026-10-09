# 0016 — Import through journaled, atomic file operations

- Status: accepted
- Date: 2026-10-09

## Context

A completed download has to end up in the library (EF-30), under a name of the user's choosing (EF-31), replacing a lesser file without losing it (EF-33), across what the download client and sorraa each call the same folder (EF-24). The specification names the loss of files during an import or an upgrade as a high risk (section 14) and asks for journaled file operations (NF-03), a trash by default, and later a simulation mode (EA-09). Invariant 7 already reserves every move, link, copy and delete of library files to `internal/fileops`.

## Decision

- **An import is a plan, then its execution.** The plan is pure (`internal/core`): which downloaded files are which units, what each is called in the library, what it replaces. It is a list of operations that can be shown without running it, which is what the simulation mode will do.
- **Three ways to bring a file in**, a setting: `hardlink` (the default: a hard link, or a copy when source and destination are not on the same volume), `copy`, `move`. Torrents keep seeding with the first two.
- **Every operation is atomic at its destination.** A copy is written beside its destination under a `.sorraa-partial` name, synced, then renamed; a hard link and a rename are atomic by nature. A file of the library is therefore whole or absent, never half-written.
- **Every operation is journaled before it runs** in the `file_operations` table: kind, source, destination, state (`planned`, then `done` or `failed` with the error). `fileops` writes through a port it declares; `store` implements it. At start, operations left `planned` are settled: leftovers of copies are removed and the row is closed as failed. The import job that planned them is still in the queue (ADR 0013) and runs again; every operation is idempotent (a destination that is already the same file is done).
- **Nothing is deleted by an import.** A file that is replaced goes to the trash: `.sorraa-trash/<date>/…` at the root of its root folder, so that the move never crosses a volume. Emptying the trash is a separate, explicit operation (EF-35).
- **What the library holds is a row** of `media_files`: one per unit and version, with the quality, revision, languages and format score the decision engine needs to judge an upgrade. A file that holds several episodes has one row per episode.
- **Paths of a download client are translated** by per-client mappings (remote prefix → local prefix), the longest matching prefix winning. Without a mapping the path is used as the client gives it.
- A grab moves from `completed` to `imported`, or to `import_failed` with the reason; a failed import can be asked for again.

## Consequences

- A crash at any point leaves the library consistent: no half-written file, no file lost, and the job runs again.
- The trash grows until it is emptied; it lives inside the root folders, hidden from media servers by its leading dot on most of them.
- Hard links need the download folder and the library on the same volume, which Docker users must arrange with a single mount; otherwise the import costs a copy, and the outcome of the import says which was done.
- The plan being pure, naming and matching are tested without touching a disk.
- `media_files` is the truth of what is held; a file removed outside sorraa is not noticed until a scan exists (EF-32, EF-34).

## Alternatives considered

- **A write-ahead journal file next to the database**: one more format and its own recovery, for what a table in a transactional database already gives.
- **Copy in place without a temporary name**: a crash leaves a truncated file a media server would index.
- **Deleting replaced files**: against EF-33 and the main risk of the product.
- **Asking the download client to move files**: ties the import to one client and to its idea of the paths.
- **A trash in the data directory**: usually another volume than the library, so every replacement would cost a copy and could fail for lack of space.
