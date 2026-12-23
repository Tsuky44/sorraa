# 0083. A season the library cuts otherwise is read by the number counted from the first episode

- Status: Accepted
- Date: 2026-12-23
- Builds on 0080 (a season whose releases join episodes).

## Context

On the user's server, six packs of One Piece were downloaded and never imported (`no_matching_file`), and each kept its season from being searched. TMDb numbers the episodes of that series without starting again at each season (season 21 holds episodes 892 to 1088), and cuts its seasons elsewhere than the releases do. Three ways to name the files were not read, though each says which episode it is:

- `One Piece 0878 Multi ''…'' 2019`: `Multi`, written that way, was not taken for the language tag that closes the title, and the year made the number doubtful.
- `0892 One Piece S21E001 Multi`: the season and the episode are those of the release; the number before the title is the one that counts from the first episode. It was read as a word of the title.
- `One.Piece.E575`, in a pack named season 16: 575 is in season 14 of the library, and a number was only looked for in the season the release says.

## Decision

- **A number followed by `Multi`, in any case, is an episode**: the tag closes the title.
- **The number that opens a name that gives its season and episode as well is kept apart** (`Counted`), the title left as it was: `911 Lone Star S01E01` opens with one too.
- **It is the episode when the files show it**: the media has none of the episodes the files give that season, and the number and the episode go up together in at least two files and in half of those of the season. A file out of step is left out.
- **Numbers above the length of the longest season count from the first episode of the series**, whatever season the release says, when the series has them all. A number a season could hold is left as before.

## Consequences

- Four of the six packs are read whole. Their import has to be asked for again once.
- The two others (`S14E01` to `S14E60`, `S15E01` to `S15E58`) number their seasons from 1, and cut them otherwise than TMDb: nothing in their names says which episode each is. They stay failed.

## Alternatives considered

- **Mapping a season that has no common number by its place** (the first file to the first episode): wrong as soon as the seasons are cut elsewhere, which is the case here (60 files for 58 episodes).
- **Reading the opening number whenever there is one**: a title may open with a number, and the season of the name is right for nearly every series.
