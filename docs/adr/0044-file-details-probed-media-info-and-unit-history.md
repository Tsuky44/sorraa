# 0044. File details: probed media info, held-file details and unit history

- Status: Accepted
- Date: 2026-11-26

## Context

The page of a media lists its episodes with a state and nothing of the files the server holds. The user asked to see, per episode and for a film, what is really on disk: quality, size, audio and subtitle languages, video codec, resolution, group, file name, the custom formats found and the score the profile gives, when the file arrived, and the history of the unit from that date (UI-05, EF-41). A season card should sum up its files.

What exists falls short:

- `GET /media/{mediaId}` gives for a file its path, size, quality, release name and import date. The database keeps more (languages, subtitles, revision, format score) that the API does not show.
- ffprobe reads only the languages of the audio and subtitle tracks (ADR 0026), is not in the Docker image, and `ProbeLibrary`, which probes the files already held, is called by nothing. On the live library no file has been probed: codec and resolution are known only when a name states them, and the files taken over from Sonarr and Radarr carry names that state neither (EF-34).
- The custom formats a file matched at its import are not kept: only their sum is.
- `GET /events` filters by media, not by film, season or episode.

The screens were drawn first, with data of the live instance, and validated by the user on 2026-11-26.

## Decision

### What ffprobe reads, and where it is kept (EF-34)

- **The probe reads the streams and the container**, not only the languages: the video stream (codec, width, height, bits per colour, HDR formats), every audio stream (codec, channels, layout, language, default), every subtitle stream (codec, language, forced), the duration and the overall bit rate. HDR is told from what the stream header says: PQ transfer is `hdr10`, HLG is `hlg`, a Dolby Vision configuration record is `dv`. HDR10+ lives in the frames, which the probe does not read: a file is not called HDR10+ from its probe.
- **Kept as one JSON document in `media_files.media_info`**, empty for a file never probed. Nothing filters or sorts on it in SQL: the languages a filter needs stay in their columns, filled as before. The document starts with its version (`"v": 1`), so a later probe that reads more can tell the files to probe again.
- **The probe of the library runs as a periodic job** (`library.probe`, at start then every 6 hours, a lane of its own): it takes the files without media info, probes each once (a file holding several episodes once), and records the media info with the tracks. A file whose tracks were probed before this decision is probed again for its media info. When ffprobe cannot be run, the pass stops at the first file and says so in the log, instead of walking the library for nothing.
- **ffprobe is in the Docker image** (Alpine's `ffmpeg` package, which carries it). Outside the image it is looked up in the `PATH`, as before.

### The files of a media in detail (UI-05)

- **`GET /media/{mediaId}/files`** returns every file the versions of a media hold, with what `GET /media/{mediaId}` already says of it and:
  - the stored engine terms: revision, audio and subtitle languages (probed or from the name, `tracksProbed` tells which), the format score kept at import;
  - `name`: what the name says, as a `ReleaseInfo` read from the release name when the file came from a grab, else from the name of the file (`nameFrom`);
  - `mediaInfo`: what the probe read, absent until the file is probed;
  - `formats` and `currentFormatScore`: the custom formats the file matches with the profile of its version as it is now, worked out from its name, its size and its stored languages, and their sum. The stored score is the one upgrades are weighed against (ADR 0038); the two differ when the profile changed since the import, and the screen says so;
  - `belowCutoff`: its quality is under the cutoff of the profile, the rule the library already uses for `cutoff_unmet`;
  - `upgraded`: the latest import of the unit replaced a file (`upgraded` event) rather than filling an empty place.
- The answer also gives, per version, the terms of its profile (`ProfileTerms`, as in ADR 0039), so a screen can place a score between the least score and the score cutoff without a second call.
- The list is bounded by the units of the media, as `Media.files` already is; it is not paginated.
- `GET /media/{mediaId}` is left as it is: the library listing and the page header do not pay for the parsing and the scoring.

### History of a unit (EF-41)

- **`GET /events` takes `unitId`**: the events of that unit; for an episode, those of its season too, since a season pack is grabbed and failed for the season. Used with `mediaId`, it reads through the index on media.

### Screens

- The season card shows in its header the size of its files, the qualities held with their count, the least and greatest score against the score cutoff, how many episodes are under the quality cutoff, the languages and the date of the latest arrival. These are worked out by the client from `GET /media/{mediaId}/files`.
- An episode row shows the quality, the languages, the size, the score and the arrival date; it unfolds into the file, its content (probed, else from the name, the source said), and its score format by format. The date opens the history of the unit in a window, with the "why" of each grab (ADR 0039).
- A film shows the same detail for its one file in its summary.

## Consequences

- One migration: one column on `media_files`, empty by default. Nothing is rewritten; the first runs of the job fill it.
- The image grows by what Alpine's `ffmpeg` brings. Probing a large library over a network share takes a while the first time; it runs in its own lane and never blocks imports or searches.
- The probe stays a connector behind the `TrackProber` port; the core gets a `MediaInfo` type with no I/O.
- The formats of a file are worked out on each call. For the largest media of the live library (416 episodes) this is a few hundred parses and decisions, well under the cost of reading the media.
- A file taken over from another tool keeps the names of its release unknown: what its name and its probe say is all there is.
- Reading the languages of names written by Sonarr and Radarr (`[FR+EN]`) is a parser matter, handled apart.

## Alternatives considered

- **Media info in columns** (codec, width, height…): typed, but a column per field for data nothing queries, and a migration for each field a later probe reads.
- **Keeping the formats of a file at import**: exact for that day, but it needs a migration of every file and says nothing of the profile as it is now, which is what the user tunes.
- **Adding the detail to `GET /media/{mediaId}`**: one call fewer, but every reader of a media, the library first, would parse and score every file.
- **Probing at the request**: no job and no column, but a page of 400 episodes would wait for 400 probes over the share.
