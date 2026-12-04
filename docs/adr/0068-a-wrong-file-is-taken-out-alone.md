# 0068. A wrong file is taken out alone

- Status: Accepted
- Date: 2026-12-05
- Builds on 0022 (removing a media or a season) and 0031 (the trash).

## Context

Eight episodes of One Piece (2023) were imported as the first eight of One Piece (1999) (ADR 0067). The API could remove a whole media or a whole season, with their files deleted for good, not one file: the user had to reach the disk of the server, then rescan the library. The user wants it done through the API, without a button in the interface.

## Decision

- **`DELETE /media/{mediaId}/files/{fileId}` takes one file out of the library**: the file goes to the trash of its root folder, where it can be taken back until the trash is emptied at midnight, and the media forgets it. A file holding several episodes is forgotten for each of them.
- **Its film or episode stays monitored**: the next search looks for it again, which is what a wrong file calls for.
- The history gets a `deleted` event about the film or episode, whose message is the path of the file.
- Files are given their `id` in `Media.files` and in the detailed files, to be named by it.
- No button: the user asked for none.

## Consequences

- The release of the wrong file is not put on the blocklist: what made it be taken has to be fixed, as ADR 0067 did for its year.
- A file whose root folder is gone is only forgotten.
