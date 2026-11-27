# 0056. A file of the trash can be listed and put back

- Status: Accepted
- Date: 2026-11-28

## Context

A file an import replaces goes to the trash of its root folder and is deleted at the next midnight (ADR 0031). Until then it could only be recovered by hand, on the server: the API measured the trash (how many files, how large) and emptied it, nothing more.

On the user's server on 2026-11-27, four imports relaunched by hand replaced files the library was better off with (a 2160p by a 1080p). Nothing told which files the trash held, and nothing could put one back without a shell on the server.

## Decision

- **The trash is listed**: `GET /trash/files` gives every file of the trash of every root folder, with its root folder, its path from the root folder (`.sorraa-trash/2026-11-28/…`), its day and its size.
- **A file of the trash is put back for a media**: `POST /trash/restore` takes the root folder, the path as listed and the media. The file is read as the library reads a file it finds on disk (its name tells the film or the episodes, the quality, the languages); a video that is no episode of the series named is refused, before anything moves; a film takes the video it is given.
- **It takes the place of what the version holds now**: the file goes beside the one held for its units (in the folder of the media when none is), under the name it had; the file it displaces goes to the trash of the day in its turn, unless another unit still holds it. Putting a file back is undone the same way.
- **The trash only keeps the name of a file**, not the media it was of: the caller names the media. Nothing is recorded when a file is trashed.

## Consequences

- A file put back is registered from its name: its tracks are read again like those of any file found on disk, and the history says it as an import.
- The delay does not change: a file not put back before midnight is gone.
- The interface does not show the trash yet; the API does.

## Alternatives considered

- **Recording, for each trashed file, the media and the units it was held for**: the restore would need no media, but the files already in the trash when this was written would have none.
- **Only moving the file out of the trash**: the library would still hold the other file, and two videos of the same film would sit side by side until a rescan.
- **Keeping the trash longer**: it is the room an upgrade frees; ADR 0031 chose the day.
