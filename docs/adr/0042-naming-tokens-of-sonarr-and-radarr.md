# 0042. Naming tokens of Sonarr and Radarr, and naming options per kind

- Status: Accepted
- Date: 2026-11-26

## Context

The naming templates of `EF-31` use tokens of sorraa's own (`{title}`, `{season:00}`, `{quality}`…). A library moved from Sonarr and Radarr comes with formats written in their tokens (`{Movie Title} ({Release Year}) {MediaInfo AudioLanguages} - {Quality Full}`), and files already named by them (`17 Again (2009) [EN+FR] - Remux-1080p.mkv`). Typing the formats again in other tokens is error-prone, and a format that writes qualities another way (`WEB-DL-1080p` for `WEBDL-1080p`) makes the bulk renaming of ADR 0037 propose a change for every file of the library.

Sonarr and Radarr also set, per kind of media, whether files are renamed at all, what becomes of the characters a file system refuses and of colons, and how a file of several episodes is numbered. sorraa has one fixed behaviour for each.

What follows is taken from their public documentation (wiki.servarr.com, settings pages) and from their screens as the user showed them, never from their code (clean room).

## Decision

### Tokens

- **A template may mix sorraa's tokens and theirs.** A token whose body is exactly one of sorraa's names (`{title}`, `{season:00}`) keeps its meaning; anything else is read as one of theirs. The two sets do not overlap: theirs are written in words with capitals (`{Movie Title}`), sorraa's in lower case with underscores.
- **The tokens documented for movies, series and episodes are understood**, grouped as they list them: titles (`Title`, `CleanTitle`, `TitleThe`, `TitleYear`, `TitleWithoutYear` and their combinations, `OriginalTitle`, `TitleFirstCharacter`), year, identifiers (`ImdbId`, `TmdbId`, `TvdbId`, `TvMazeId`), `{season:00}`, `{episode:00}`, `{absolute:000}`, `{Air-Date}`, `{Air Date}`, `Episode Title`, `Episode CleanTitle`, `Quality Full`, `Quality Title`, `Quality Proper`, `Quality Real`, the `MediaInfo` tokens, `Edition Tags`, `Custom Formats`, `Custom Format:Name`, `Release Group`, `Release Hash`, `Original Title`, `Original Filename`.
- **How a token is written changes its value as documented**: the character between its words is the one put between the words of the value (`{Movie.Title}` gives `The.Matrix`), capitals or lower case throughout ask for the value in capitals or lower case, `:30` and `:-30` truncate to 30 bytes from the start or the end, ellipsis included, and `:EN+DE`, `:-DE` and a final `+` filter the languages of the `MediaInfo` language tokens. Token names are read whatever their case and with or without a separator between their words (`{Mediainfo AudioCodec}`).
- **Text inside the braces goes with the value**: `{-Release Group}`, `{[Quality Full]}` and `{Edition Tags }` write their text only when the token has a value. A token inside a pair of braces (`{imdb-{ImdbId}}`, `{{Edition Tags}}`) writes the outer braces and their text around its value, or nothing.
- **Qualities are written as they write them**: `WEBDL-1080p`, `WEBRip-720p`, `Bluray-2160p`, `HDTV-720p`, `DVD`, `SDTV`, and a remux as `Remux-1080p` for a film and `Bluray-1080p Remux` for an episode. `{Quality Full}` adds `Proper` or `Repack`. sorraa's `{quality}` keeps `WEB-DL-1080p`.
- **Media info comes from what sorraa knows of the file**: audio languages from its tracks when probed (`[FR+EN]`, two-letter codes in capitals; `AudioLanguages` leaves out English when it is the only language, `AudioLanguagesAll` does not), the rest from the name of the file or of its release, as for sorraa's own tokens (EF-34 is still open).
- **Tokens sorraa has no value for yet are accepted and write nothing**: `Movie Collection` and its variants, `Movie Certification`, `TvMazeId`, `Release Hash`, `Quality Real`, `MediaInfo 3D`. A title asked in another language (`{Movie Title:DE}`) gives the title in the language of the titles (sorraa keeps one).
- **A file of several episodes follows a style**: extend (`S01E01-02-03`), duplicate (`S01E01.S01E02`), repeat (`S01E01E02E03`), scene (`S01E01-E02-E03`), range (`S01E01-03`) or prefixed range (`S01E01-E03`). What a style repeats before a number is the text written in the template between the token before the episode and the episode: ` E` in `S{season:00} E{episode:00}`, so prefixed range gives `S01 E01- E03`, as their screens show.
- An unknown token, or one of the other kind of media (`{Series Title}` in the name of a film), is refused when the templates are saved, as an unknown token is today. The file of a film needs a title token, the file of an episode a season and an episode token, whichever set they come from.

### Options per kind

- **New settings, one per kind of media** (`naming.movie_*` and `naming.series_*` beside the templates, in the settings table: no migration):
  - *rename*: when off, an imported file keeps the name of its release when it is the only video of the download, its own name otherwise; folders still follow their templates, and the bulk renaming only moves files between folders.
  - *replace illegal characters*: when off, `: \ / > < ? * | "` are removed instead of replaced.
  - *colon replacement*: delete, dash, space dash, space dash space, or smart (` - ` for a colon followed by a space, `-` otherwise).
- **One setting for series**: the multi-episode style.
- **Without these settings sorraa names files as before**: rename and replace on, a colon replaced by a space and a dash, the scene style. A format of sorraa's own tokens gives the same name it gave.
- One episode format serves every series: sorraa has no daily or anime type of series, so the daily and anime formats of Sonarr have no counterpart.

### API

- `NamingTemplates` gains the options as optional fields (additive): left out of a save, an option keeps its stored value.
- `GET /naming-tokens` lists the tokens with their group, the templates they fit, whether sorraa has a value for them, and their value on the sample film or episode, written with the separator and the case asked; and a few ready formats per template, with what they give. The token window of the interface is drawn from it.

## Consequences

- A user pastes the formats of Sonarr and Radarr and gets the names those wrote: the bulk renaming of a library they named proposes nothing for a file whose facts are known.
- The engine of `internal/core/naming.go` reads both sets; its tests keep the cases of sorraa's tokens and add those of the user's formats.
- A legacy template whose episode token is not preceded by `E` writes a file of several episodes with the text that precedes it (`2x12-x13` where it wrote `2x12-E13`).
- Collection, certification and TvMaze identifier need the metadata to be read and stored: a later change, with a migration.

## Alternatives considered

- **Converting their formats into sorraa's tokens on paste**: a format would be shown otherwise than the user wrote it, and tokens without counterpart (`{Movie CleanTitle}`, `{[Quality Full]}`) would be lost.
- **Replacing sorraa's tokens by theirs**: every stored template would have to be rewritten, and the clients of the API that send them would break.
- **Daily and anime formats picked by how a release is numbered**: without a type of series, a series would change format from one file to the next.
