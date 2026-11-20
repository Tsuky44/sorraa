# 0032. What MULTi means is set per indexer

- Status: Accepted
- Date: 2026-11-20

## Context

A release tagged `MULTi` holds several audio tracks; its name does not say which. The decision engine took every `MULTi` to hold whatever language a profile wants: a profile wanting French accepted `Oppenheimer.2023.German.DL.1080p.BluRay` as French (`language: wanted`), since the German `DL` ("German and the original") was read as `MULTi` too.

What `MULTi` holds depends on where the release comes from. On a French tracker, the rules of the tracker make it French plus the original audio. Elsewhere, `MULTi` may be German, Italian or Spanish with the original, and says nothing of French. The name alone cannot tell; the indexer can.

## Decision

- **German `DL` is German and the original language**, not `MULTi`: the parser reads `lang=de,original`. `original` is a language code of its own (`core.LanguageOriginal`), replaced by the original language of the title when the decision engine knows it; while unknown, it is a language no profile wants.
- **`MULTi` alone guarantees no language.** A release whose only audio language is `multi` is not in a wanted language (`language: other`). One that names the wanted language beside `MULTi` (`MULTi.VFF`) still comes first, as several tracks.
- **Each indexer says what its `MULTi` holds**: `multiLanguages`, a list of ISO 639-1 codes (at most 10) on the indexer (`GET/POST/PUT /indexers`, field "MULTi means" of the indexer form). A release read from that indexer, in a search or a feed, that says `MULTi` gets those languages added to its own (`ReleaseInfo.FromIndexer`). The import of a grab adds them too, from the indexer the grab came from, so that a file whose tracks cannot be probed keeps what its release meant. An empty list, the default of a new indexer, adds nothing.
- **Migration 0036** adds `indexers.multi_languages` (comma-separated codes, as the other language columns). So that nothing an installation does changes on upgrade, it fills it, for the indexers that exist, with every language a quality profile wants: what `MULTi` meant for them until now. For the same reason, a file of the library whose only language is `multi` and whose tracks were never probed gets those languages beside `multi`: it was taken for them.

## Consequences

- A French profile no longer takes a German or Italian `MULTi`, nor a German `DL`, for French.
- An indexer added after the upgrade has to be told what its `MULTi` holds; until it is, its `MULTi` releases count as being in another language. Releases that name their language (`MULTi.VFF`, `MULTi.TRUEFRENCH`) are not concerned.
- The release tester (`POST /release-evaluations`) knows no indexer: there, `MULTi` alone guarantees nothing.
- A file imported from a folder, without a grab, keeps a bare `multi` when its tracks cannot be read: it is then a candidate for replacement by a release in a wanted language.

## Alternatives considered

- A setting for the whole installation ("`MULTi` holds French"): wrong as soon as one indexer is not French, which is exactly the case to fix.
- Keeping `MULTi` as wanted and only fixing German `DL`: Italian and Spanish trackers tag `MULTi` too.
- Guessing the language of a tracker from its name or its categories: Newznab and Torznab do not state it, and a guess would be silent.
- Starting existing indexers with an empty list: every `MULTi` held or found would turn into another language at once, and a library would start replacing files it was content with.
