# 0026. Language tiers: the wanted language, then several audio tracks

- Status: Accepted
- Date: 2026-10-26

## Context

A profile that wants a language already put it before the quality: a release in the wanted language replaces a file that is not, a file in the wanted language is never given up for one that is not (EF-11). Two things were missing. A release that holds several audio tracks, the wanted language among them (the usual MULTi of the indexers in use), counted as the wanted language and no more, so it never replaced a file in that language alone. And the active search only looked again for a file below the cutoff of its quality: a file at the cutoff, in another language, waited for a feed to show a better release.

## Decision

- **Three tiers per profile that wants a language**: another language, the wanted language, several audio tracks with the wanted language among them. A tag that names languages (`German.DL`) counts only when the wanted one is named. A profile that wants no language has one tier and no preference.
- **The tier comes before the quality**, as the wanted language already did: a better tier replaces the held file whatever the quality when the held file is in another language; several tracks replace the wanted language alone at a quality that is not lower; a release in a lower tier is never taken for a better quality (`language_not_wanted`, and `multilingual_lost` for a file with several tracks). `CompareDecisions` ranks releases the same way, and `Decision.multilingual` exposes it.
- **The active search looks again for a file at its quality cutoff** when its audio is not in the best tier the profile can have (`QualityProfile.LanguageUpgradable`); a file that states no language is taken to be in the original language of the title, as the engine does. The usual backoff of a search that finds nothing applies.
- **An upgrade that changes the audio languages is not marginal** at the same quality, so it does not pause the unit.
- `[Multi-Subs]` (subtitles in several languages) no longer reads as several audio tracks.

## Consequences

- A library full of single-language files is searched again, a bounded number of units per pass and with the daily backoff, for a file with several tracks. A profile that does not want a language is not affected.
- The "cutoff unmet" list still goes by quality only.
- A multi tag is trusted as the name states it; only the tracks read after the import (ffprobe) tell the truth, and the next decision uses those.

## Alternatives considered

- A profile setting for the preference of several tracks: more to configure for what the indexers in use always offer; it can come when a profile needs the opposite.
- Putting the quality before several tracks: a better quality in a single language would then take the place of a file that has both languages.
