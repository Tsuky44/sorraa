# 0047. Reading the names of held files again

- Status: Accepted
- Date: 2026-11-26

## Context

The files of a library moved from Sonarr and Radarr are named by their `{MediaInfo AudioLanguages}` and `{Quality Full}` tokens, and sorraa writes the same tokens (ADR 0042): `Game of Thrones - S08 E03 [FR+EN] Bluray-2160p.mkv`, `Twisters (2024) [FR+EN] - Bluray-2160p.mkv`. The reading of names (`internal/parser`) did not read the languages in brackets, and took the resolution after the last hyphen (`-2160p`) for a release group. On the user's server, 8,601 of the 8,816 file names gave no language and 8,045 a false group.

The import of an existing folder (EF-32) records what the name of a file says when the file comes in. Every file taken over from the other tools was recorded with no language and a format score worked out without them. The decision engine then weighed releases against files it thought had no language: Twisters, held in French and English, was taken again by the scheduled search on 2026-11-26 for a gain in language and in score.

Correcting the parser fixes the files imported from now on. The files already recorded keep what was read then: nothing reads their names again, and the probing of tracks (`Importer.ProbeLibrary`) is wired to nothing and has no ffprobe in the image.

## Decision

- **The parser reads a list of languages in brackets**: codes of two letters joined by `+` (`[FR+EN]`, `[DA+DE+EN+…]`), languages named in full with or without a region (`English (US)`), the `--` a language filter writes, and the three-letter codes that name no language (`zxx`, `und`, `mis`, `mul`, `qaa`–`qtz`), which add nothing. A single code in brackets is a language only when it is one the parser also reads by name (`[FR]`, not `[DV]`). Only the first list of a name is read: a second may list the subtitles, written the same way. A technical word after the last hyphen (`Bluray-2160p`) and a list of languages at the end are no group.
- **A reading of the names (`NameReader`) reads the name of each held file whose tracks were never probed** as an import reads it today: the file's own name, and for what it is silent about, the name of its release, or of its first folder for a file that came from no release. Nothing is imported, moved or renamed.
  - The languages read are **added** to those the file holds, never put in their place: a MULTi its indexer spelled out (ADR 0032) stays.
  - The format score is worked out again against the profile of the file's version and the current custom formats. The recorded quality is kept.
  - A file whose tracks were probed is left alone: the store refuses to write over it (`tracks_probed = 0` in the update).
- **It runs three ways**, as the user asked:
  - **once, on every file, after an upgrade that reads names better**: the job `library.read_names` compares the setting `library.name_reading_revision` with `NameReadingRevision`, reads every file when the setting is behind, and records the revision. A later change of the parser that reads more in the names of files raises the constant;
  - **each day, on the files that state no language**, by the same job: when every file states one, it changes nothing;
  - **on demand**, by `POST /library/name-readings` and the button "Read file names again" of the Health section, on every file. It answers how many files were read, changed, and left to their tracks.

## Consequences

- After the upgrade, the files taken over from Sonarr and Radarr have their languages and a score that counts them; the scheduled search no longer sees a gain in language over them.
- The reading never takes a language away: a language read wrongly before stays until the tracks are probed (EF-34) or the file is replaced.
- The setting is one more key of the `settings` table; no column or table changes.
- A file whose name states no language stays without one. Sonarr's and Radarr's `AudioLanguages` leaves out English when it is the only language: such files are most likely in English, but the name does not say it and nothing is guessed.

## Alternatives considered

- **A migration in SQL**: the names are read by Go code, which a migration cannot call; and a migration runs once, while the parser keeps improving.
- **Putting the languages read in place of those held**: it would drop the languages that came from the indexer of a release rather than its name.
- **Reading the names only on demand**: the user would have to know that the files are wrong to fix them.
