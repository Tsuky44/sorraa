# 0069. The episode order of a series drives its file names and its webhooks

- Status: Accepted
- Date: 2026-12-07
- Builds on 0037 (bulk library renaming), 0042 (naming tokens), 0043 (the `renamed` event) and 0020 (webhooks follow the history).

## Context

A series can follow an episode group of TMDb instead of its aired order (`EF-05`). sorraa picks the group that recognises the releases it sees (rescan, folder import), or the user chooses one (`PUT /media/{id}/episode-order`). Until now the group only served to read release names, and the files were still named and shelved in the aired order. Blue Box airs on TMDb as one season of 34 episodes, which streaming platforms split in two. Its releases come as `S02E05`, and sorraa follows the "Seasons" group, yet the file landed in `Season 01/Blue Box - S01E30 - ….mkv`. A receiver such as MediaHub, and Onyx behind it, could not tell which numbering a file name or a webhook used. When files were renamed, a receiver could not tell which file went where either: the `renamed` event of ADR 0043 only says the new path of one file, or `<n> files`.

## Decision

- **Names follow the order.** When the naming context is built, the episodes take the numbers the chosen group gives them. `{season}`, `{episode}` and the season folder follow (the specials folder for season 0 of the group), and so does the placeholder title (`Episode 5`), in sorraa's tokens as in those of ADR 0042. The absolute number keeps counting in the aired order. An episode the group does not list, and a series with no group (`episodeGroupId` empty), keep their aired numbers: nothing changes for them.
- **A change of order renames nothing by itself.** Files stay where they are until the user previews and applies the renaming with the bulk mechanism of ADR 0037 (`POST /library/renames` with the `mediaId`). Its plan now shows the moves the new order calls for. The interface proposes it after a change of order on the page of the series, and next to a series a rescan read by another order.
- **A `renamed` event keeps the files it moved.** It stays one event per media and pass (ADR 0043). The JSON detail of the event (`events.detail`, ADR 0039) now lists each file moved: where it was, where it is, and the first unit it holds. This applies both to the library renaming and to a rename after a title changed. No column is added.
- **Webhooks state the order and the moves.**
  - `media.episodeGroupId` is sent for every event about a series: `""` for the aired order of TMDb, otherwise the id of the TMDb episode group.
  - `unit.season` and `unit.episode` are numbered in that order, as the file names are. A season unit that the group spreads over several of its own keeps its aired number.
  - A `renamed` delivery lists `renames`: each file with `path`, `absolutePath`, `previousPath`, `previousAbsolutePath` and its `unit`. When one file was renamed, the payload also says it at the top level (`path`, `absolutePath`, `previousPath`, `previousAbsolutePath`, `unit`), as an import says its file.
- **The API states the order of each episode.** `Unit` gains `groupSeasonNumber` and `groupEpisodeNumber` when the series follows a group that lists the episode. The web interface groups and numbers the episodes of a series by them.

## Consequences

- With a group chosen, imports land in the group's season folders right away. Files already in the library move only when the user applies the renaming.
- A receiver must read `episodeGroupId` before trusting `unit.season` / `unit.episode`. To map them back to aired episodes it must know the same TMDb episode group. The order and the numbers are those at delivery time, not at the time of the event.
- Loading the media for each series event costs one read per delivery. Deliveries run in batches of 50 every 15 seconds, which keeps it small.
- The `renamed` events written before carry no list: their deliveries keep only `message`.
- The season numbers of a group come from TMDb's group order (`order` of each group season). A group whose first regular season has order 0 would shelve it as specials. The release matching already relies on the same numbering.

## Alternatives considered

- **Renaming at once when the order changes**: it moves files without a preview, against ADR 0037 and EA-09. A rescan that adopts an order would also move a whole series unasked.
- **One `renamed` event per file**: it gives each file its own line in the history. But a person with a notification would get one message per episode (34 for Blue Box), which ADR 0043 avoids on purpose.
- **A column for the previous path**: it holds one file, while an event of ADR 0043 is about every file of a media. The JSON detail already exists for what an event keeps.
- **Sending the aired numbers in webhooks with the group id alongside**: the receiver would see `S01E30` while the file is named `S02E05`. The numbers of the file name are the ones a receiver can check against the file.
