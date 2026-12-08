# 0070. The seasons of a series are those of the order it follows, and a request can set that order

- Status: Accepted
- Date: 2026-12-08
- Builds on 0069 (the episode order drives names and webhooks) and 0017 (requests).

## Context

Blue Box airs on TMDb as one season of 37 episodes. Streaming platforms split it into a season of 25 episodes and a season of 12, and so does its "Seasons" episode group. Since ADR 0069, sorraa names files in the order a series follows. Requests, monitoring, progress, availability and season removal still counted aired seasons, though. A companion that showed "Season 1" and "Season 2" could only ask for season 1, the whole aired season, and the request then downloaded the entire series. Without the group there is no season 2 to ask for at all.

The person who asks sees the seasons before sorraa knows the series. So the split has to be chosen on the requesting side, by MediaHub. sorraa must follow it.

## Decision

- **The seasons of a series are the seasons of the order it follows.** That means the seasons of its chosen episode group, or the aired seasons when it has none. Units stay those of the aired order. A season of the group is the set of episodes the group puts in it, plus each aired season that lies wholly inside it (`Media.SeasonScope`). An aired season that the group spreads over several of its own belongs to none of them (`Media.SpreadSeason`).
- **Everything that counts seasons uses that order**:
  - the seasons a request asks for, and the seasons it monitors and unmonitors;
  - the progress and download summary of a request;
  - the seasons of `GET /availability`;
  - the search of some seasons;
  - `DELETE /media/{id}/seasons/{n}`.

  An aired season that the group spreads is monitored while one of its episodes is. It is never looked for as a pack: no single-season release holds it, so its episodes are looked for one by one. A pack of an aired season that the group renumbers whole is searched under the group's number.
- **A request can carry the order its seasons are numbered in.** `RequestDraft.episodeGroupId` is either one of the series' TMDb episode groups or `""` for the aired order. Once a request sets it, the series follows that order from then on, as `PUT /media/{id}/episode-order` would set it. Files already held keep their names until the user applies the renaming (ADR 0069). When the field is absent, the series keeps the order it has. A group the series does not have is a 400.
- **The availability states the order.** `Availability.episodeGroupId` tells a companion which order the `seasons` are numbered in.
- **A season the order no longer has is pending, not an error.** A request keeps the season numbers it was made with. If the order changes later, a season it lists may no longer exist. That season reads as pending with nothing in it, and the request and its listing still load. This replaces the test that made `RequestProgress` fail on a season the media lacks.

## Consequences

- MediaHub chooses the split (for example, the "Seasons" group of a series TMDb airs as one season). It sends that split with each request and reads it back from the availability. Asking for season 2 of Blue Box monitors and looks for its last 12 episodes only.
- A request in another order than the one a series follows changes that order for every request of the series. Seasons that earlier requests named in the old order are read in the new one.
- The pack of a group season that is only part of an aired season is not taken yet: a `Blue Box S02` pack names no unit. Its episodes come one by one. Taking such packs needs a release that serves a set of episodes without a season unit, and is left for later.
- `GET /availability` and request progress now count the episodes of a group season. Without a group, nothing changes: the season of an episode is its aired one.

## Alternatives considered

- **Units for the seasons of the group.** A group season would get a unit of its own, monitored and searched like an aired season. Units come from the aired order of the metadata source and are kept across refreshes, files and history. A second set of seasons would have to be reconciled with them on every change of order.
- **sorraa choosing the split by itself.** sorraa learns a series only when it is asked for it. By then the person has already seen, and asked for, the seasons that MediaHub and Onyx showed.
- **Translating group seasons to aired seasons in MediaHub.** Season 2 of Blue Box is part of aired season 1. There is no aired season to translate it to.
