# 0038. Format ladders, score thresholds and profile presets

- Status: Accepted
- Date: 2026-11-26

## Context

A profile scores custom formats and turns a release away under a least score (EF-12). Setting up a real profile showed what is missing:

- A size preference is ten formats ("under 2 GB", "2 to 5 GB"…) that only make sense together, and nothing says they are one thing: a gap or an overlap between two of them goes unseen, and the explanation of a decision lists a format where it should name a step of a scale.
- A profile cannot say "good enough": a held file is replaced for one more point of score, for ever. ADR 0024 pauses a unit after a marginal upgrade; it does not keep the upgrade from being grabbed.
- Forbidding a format is done with a score of -1000, which reads as a number and rejects with `format_score_too_low`, not with the format that caused it.
- A release cannot be told free of ratio (freeleech): the connectors do not read what the indexer says of it.
- A condition is either wanted or negated. Within a kind one plain condition is enough; a format cannot ask for two patterns of the name at once.
- Nothing of a format reaches the name of the imported file.
- Formats written elsewhere, and a whole profile, are typed again by hand.

The interface was drawn first (profile screen with a simulator, comparison of profiles, new profile from a preset, import with a preview); this decision is what those screens need from the model and the API.

## Decision

### Ladders

- **A ladder is an ordered list of custom formats, its tiers, of which a release has at most one**: the first that matches, in the order of the ladder. A tier is a `CustomFormat` like any other, with its conditions and its score in each profile; it only carries the ladder it belongs to and its place in it (`custom_formats.ladder_id`, `position`, and a `format_ladders` table for the name and the options). A format outside any ladder behaves as today.
- **The engine weighs ladders before the other formats**: per ladder, tiers in order, the first match counts and the others are not looked at. `FormatMatch` gains the name of the ladder, so an explanation reads "Size: tier 5 to 8 GB, +600".
- **A ladder that measures the size is checked when it is saved**: its tiers must be bounds that follow each other with no gap and no overlap, the last one open. Within such a ladder a bound belongs to the tier it opens: the lower bound is included, the upper one is not. Other ladders are not checked: their order is their meaning.
- **A size ladder may count a season pack per episode** (`per_episode`): the size is divided by the number of episodes of the season, given in `Target`. When that number is not known the size is taken whole.
- Deleting a ladder deletes its tiers and their scores; a tier cannot be moved out of its ladder, it is deleted and made again.

### Conditions

- **A condition may be required** (`custom_format_conditions.required`): it has to hold itself, whatever the others of its kind do. Without it the rule of today stands (one plain condition per kind is enough, every kind must agree, no negated one may hold). Existing conditions read as not required.
- **New kind `indexer_flag`**, compared with what the indexer says of the release (`ReleaseInfo.Flags`). The first value is `freeleech`; the indexer connectors fill it from their own answer, and a release that says nothing has no flag. Other values come when a connector can read them.

### Profile

- **`FormatScoreCutoff`**: once the held file reaches it, a better score no longer replaces it at the same quality (new reason `format_score_cutoff_reached`). 0 means none, as today.
- **`MinFormatScoreGain`**: at the same quality a release replaces the held file only when its score is higher by at least this much (new reason `format_score_gain_too_low`, with both scores). The default is 1, which is the behaviour of today. A proper or a repack at the same score still replaces, as before.
- **A profile forbids a format** (`quality_profile_format_scores.forbidden`): a release that has it is rejected with `format_forbidden`, naming the format, whatever its score. For a ladder, forbidding a tier forbids the releases that land on it.
- The language and the quality keep their strict order (ADR 0026, 0034): the cutoff and the gain only speak within a quality.
- The active search does not look again for a file that is at its quality cutoff and under the score cutoff; the feed still upgrades it. Searching for score alone can be added behind the same backoff as `LanguageUpgradable` if the feed proves too slow.

### File name

- **A format may be written in the name of the file** (`custom_formats.in_filename`), through a new naming token `{formats}`: the names of the matching formats that ask for it, in the order of the profile, separated by a space. The token is empty when none does. The formats are those of the release at the time of the import.

### Import and presets

- **Formats exported as JSON by Sonarr or Radarr are imported with a preview.** `internal/arrimport` reads the documents (one or several, one after the other) into drafts; `POST /custom-formats/import-preview` returns what would be made and every doubt. What the user keeps is then created through `/custom-formats` and `/format-ladders`, like anything typed by hand: there is no second way to create a format. Only the shape of the export is used, as observed in files a user provides (clean room).
- **The preview proposes ladders**: formats that are size bounds following each other, or resolutions, are grouped. Formats that can hold together on one release (two words of a name) are never grouped: they stay formats, and a ladder of them is made by hand. A proposed ladder can also be created as separate formats, or left out.
- **A profile preset is a whole profile shipped with sorraa**: qualities, cutoff, thresholds, ladders, formats and scores, as one embedded document per preset. `GET /quality-profile-presets` lists them with their content; `POST /quality-profile-presets/{id}/apply` makes a profile from one, under a name the caller gives.
- **Applying a preset copies it.** A ladder or a format of the same name and the same definition is reused; one of the same name and another definition is made next to it under a new name, and the answer says so. Nothing links the profile to its preset afterwards: an update of sorraa never changes a profile.
- Three presets to begin with: a plain one (the quality alone decides, no scored format), and "4K & HD" for series and for films, the two profiles this decision was drawn from. They differ by their size ladder (per episode up to 30 GB, per film up to 60 GB) and by the kind of media they are the default for. An empty profile is not a preset, it is the creation that exists.
- **A pattern the engine cannot compile is never dropped silently.** Name patterns are compiled without backtracking (EF-12), so a look-ahead or a look-behind does not read. The preview reports it; a negative look-ahead that follows a word is offered as two conditions, the word wanted and the word with its suffix negated, and anything else is left to the user to rewrite.

### Simulation

- **The release tester takes profiles that are not saved**: `POST /quality-profile-simulations` weighs a list of releases (name, size, flags, episodes of a pack) against one or several profile drafts and returns a `Decision` per pair. The request says what MULTi holds, as an indexer does (ADR 0032): without it, MULTi alone guarantees no language. The profile screen and the comparison of profiles show its answer; nothing is stored.

## Consequences

- One migration: `format_ladders`, three columns on `custom_formats`, one on `custom_format_conditions`, one on `quality_profile_format_scores`, two on `quality_profiles`. Existing data keep their meaning without being rewritten.
- The API stays additive (ADR 0007): new fields with defaults, new routes, three new rejection reasons. A tier carries what its ladder says (`LadderName`, `PerEpisode`), so weighing a release needs the formats alone.
- Applying a preset is several writes, not one transaction: if it stops halfway, the ladders and formats already made stay and the next attempt reuses them.
- A freeleech torrent is read from the `downloadvolumefactor` of a Torznab answer, when it is 0. An indexer that does not state it gives no flag.
- `FormatScores` stays a map by format; a tier is scored like a format, so profiles, the store and the explanation need no second path.
- The score of a held file is the one worked out at its import; a profile changed afterwards compares new releases with the old sum until the file is weighed again.
- The comparison of profiles is a screen over `/quality-profiles` and the simulation: it needs nothing of its own on the server.
- Qualities that stand as equals in a profile (WEB-DL and WEBRip of one resolution) are not part of this decision.
- Community rule sets (EA-02) can use the same import and the same preview; where they are fetched from and how they are kept up to date is left to that requirement.

## Alternatives considered

- **A ladder as its own type with its own scores**: a second table of scores, a second path in the engine and in the explanation, for what is a set of formats with one more rule.
- **Ordered preferences without numbers**: the easiest to read, but one criterion can never make up for another, and a profile written with scores cannot be imported faithfully.
- **Formats as free expressions (and, or, not)**: the most powerful, and harder to fill in from a screen; no profile at hand needs it. The `required` mark covers the case that was missing.
- **Keeping -1000 as the way to forbid**: the rejection then blames the score, and a high enough sum of other formats lets the release through.
- **A profile linked to its preset and updated with it**: a profile would change under the user between two releases of sorraa; a copy can still be compared with its preset.
