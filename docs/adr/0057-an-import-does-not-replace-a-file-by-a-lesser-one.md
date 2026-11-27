# 0057. An import does not replace a file by a lesser one

- Status: Accepted
- Date: 2026-11-28

## Context

An import placed every video of a download in the place of the file the version held, whatever the two were worth: the engine weighs a release when it is taken, and nothing looked again when it was imported. On the user's server on 2026-11-27, four imports that had failed the day before were relaunched by hand: the library had since been given better files, and a 2160p was replaced by a 1080p three times, a remux by an encode once, each said "upgraded" in the history. The grabs dated from before a choice was kept with a grab (ADR 0039).

The same happens without anyone's hand when two grabs of one unit complete one after the other: the second replaces the first with the same release.

A relaunched import also could not be followed: the grab stayed `import_failed` while its import waited and ran, so the activity kept it among the failed imports, and its message on Discord, stopped at the failure, said nothing more.

## Decision

- **Before a file takes the place of the one a version holds, the import asks whether it still should**:
  - a release taken by hand always does: picking it was the user's decision;
  - when the file held is the one the release was weighed against when it was taken (the choice kept with the grab), the choice stands;
  - otherwise (the file held changed since, or the grab kept no choice) the profile says which of the two files is the better, in the order the engine weighs a release: the wanted language, the quality, the score of the formats, the revision. Neither the cutoff nor the gain the profile asks for count: they say what is worth fetching, not which file to keep. A file that is not better is left out.
- **A file left out is skipped** (`not_an_upgrade`), the others of the download are imported; a file that brings an episode the version does not hold is always placed. A download whose every file is left out fails with the code `not_an_upgrade`, and the file held stays where it is.
- **Relaunching a failed import puts the grab back to `completed`**: it waits for its import like any downloaded grab, in the same stage of the activity, and fails again with its reason if it must.
- **The message of a grab is followed past a failed import**: it says the failure and stays, so that an import relaunched changes it to "waiting for import", then to what it becomes. It is forgotten when the grab is, or after the week of ADR 0053.

## Consequences

- A second grab of a unit that completes after the first no longer replaces it by the same file: its import fails with `not_an_upgrade` and waits to be forgotten.
- A file the indexer flagged (free of ratio) scores a little less once imported, the flag being the indexer's: compared again after the file held changed, it can be left out where its release would have been taken.
- To put a lesser file in the library on purpose, take its release by hand from a search.

## Alternatives considered

- **Asking the engine whether it would take the file as a release**: a 2160p already downloaded would be refused because the 1080p held meets the cutoff, and a small gain of score because it is under the gain the profile asks for.
- **Comparing the two files whatever the grab chose**: a release taken for its flag at the indexer scores less once it is a file, and would be refused against the very file it was chosen over.
- **Refusing only a file that gains nothing**: a 1080p with more formats would still replace a 2160p, which the engine, quality before score, never chooses.
- **An option to force the import**: one more thing to state on every relaunch; a grab by hand already says it.
