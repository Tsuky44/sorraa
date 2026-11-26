# 0036. Library duplicate detection and tidy cleanup

- Status: Accepted
- Date: 2026-11-26

## Context

Libraries migrated from Sonarr and Radarr, or maintained over time across multiple root folders, accumulate redundant and useless files on disk: duplicate video files for a film or episode already held, sample clips left behind by downloads, extra/bonus clips, unlinked orphan videos, and empty or video-less directories. EA-11 asks for duplicate detection across the library, and EF-35 / EA-09 require verification before deletion and the choice between trash and permanent deletion.

## Decision

- **Scanning is read-only and happens on demand** (`POST /api/v1/library/tidy-scans`). It walks every readable root folder (skipping hidden entries, `.sorraa-trash`, and ignored NAS/OS directories) and compares disk files against `media_files`.
- **Every finding is classified** so the user can review and filter before deleting:
  - `duplicate`: an untracked video file that belongs to a film or episode already held (in the same claimed media folder, or matching a library title or another larger/better untracked file by parsed title/year or episode), alongside the kept file's path, size, and quality.
  - `identical_quality`: a second version of the same unit holding a file with the exact same quality as another version (tracked `media_files` row).
  - `sample`: an untracked sample clip (`core.IsSampleFile`).
  - `extra`: an untracked video inside an extra/bonus directory (`core.InExtraFolder`).
  - `orphan`: any other untracked video file under a root folder.
  - `empty_dir`: a directory (excluding the root folder itself) containing no video files underneath it, reporting any non-video leftover files it holds.
- **Deletion is explicit and selective** (`POST /api/v1/library/tidy-deletions`). The caller submits the verified list of items (`rootFolderId`, `path`, `isDir`, optional `mediaFileId`) and chooses `permanent: false` (default: files go to `.sorraa-trash` via `fileops.Files.Trash`, recoverable until midnight per ADR 0031) or `permanent: true` (`fileops.Files.Delete` / `DeleteDir`).
- **Safety guards**: untracked deletions verify that `path` is not currently referenced by `media_files` unless `mediaFileId` is explicitly given; directory deletions verify that no video file resides underneath. After deletion, the health check file cache is invalidated.

## Consequences

- Nothing is ever deleted automatically during a scan; users inspect every duplicate against the kept file before acting.
- Defaulting to `.sorraa-trash` protects against mistakes while still letting users free space immediately when `permanent` is chosen.
- Matching untracked duplicates by claimed folders, library titles, and parsed episode numbers avoids false positives while catching the common Sonarr/Radarr leftovers.

## Alternatives considered

- **Deleting inside `POST /library/rescans`**: rescans should remain non-destructive to disk files (ADR 0027).
- **Comparing full-file hashes across all files**: reading tens of terabytes over NAS/network mounts would make scans prohibitively slow and miss transcodes/re-encodes of the same movie or episode.
