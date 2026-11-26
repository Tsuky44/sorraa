# 0037. Bulk library renaming with verification

- Status: Accepted
- Date: 2026-11-26

## Context

Files imported from existing folders (such as libraries previously managed by Sonarr and Radarr) or placed before naming templates changed keep their old folder and file names (`EF-31`). Users need an easy way to apply sorraa's configured `NamingTemplates` across the entire library—or a single media—with a verification preview showing every `from -> to` change and any collision before files are moved on disk.

## Decision

- **Preview first, apply explicitly** (`POST /api/v1/library/renames` with `apply: false` or `true`, optional `kind`, `mediaId`, and `items` selection).
- **Group by physical file**: `media_files` rows sharing `(rootFolderID, path)` (such as multi-episode files) are grouped into a single rename operation so all episodes stay represented in `{episode:00}` and `{episode_title}` and the file is moved once.
- **Reconstruct `FileFacts` without probing**: facts are merged from the stored `media_files` record (`Quality`, `Languages`, `ReleaseName`) and `ReadReleaseName` on the current filename, falling back to `Quality.SourceAndResolution()` so templates with `{source}`, `{resolution}`, `{quality}`, or `{languages}` render accurately even for files imported from Sonarr/Radarr without a stored `release_name`.
- **Apply the full template path**: unlike incremental imports (`inFolderOf`), bulk renaming computes `NamingTemplates.MoviePath` or `NamingTemplates.EpisodePath` directly so legacy Sonarr/Radarr folder names are normalized to the configured templates.
- **Collision and case-rename safety**:
  - Preview checks whether the source exists on disk (`missing`), whether two planned renames target the same destination (`collision`), or whether another file already exists at the destination (`destination_exists`).
  - `fileops.Files.Rename` supports case-only renames on case-insensitive filesystems (Windows/macOS) via a journaled intermediate sibling name when `os.SameFile` holds and only casing differs.
  - After moving a file, empty parent folders left behind under the root folder are removed via `os.Remove` (which succeeds only when empty).
  - Each successful rename updates `media_files.path` via `MoveMediaFiles`, records an event, and invalidates the health file cache.

## Consequences

- Users can safely review every folder and file rename, uncheck individual files if needed, and see conflicts before touching disk.
- Case-only fixes (e.g. `the matrix` -> `The Matrix`) work reliably on Windows as well as Linux.
- Leaving `NamingTemplates` in `Settings -> Import et nommage` as the single source of truth keeps import and bulk rename consistent.

## Alternatives considered

- **Renaming automatically when saving naming settings**: unexpected mass disk moves on a settings save would violate EA-09 (preview first) and surprise users with large libraries.
- **Using `inFolderOf` during bulk rename**: would preserve poorly named Sonarr/Radarr folders, defeating the user's goal.
