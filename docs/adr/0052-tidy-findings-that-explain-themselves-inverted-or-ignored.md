# 0052. Tidy findings that explain themselves, and that can be inverted or ignored

- Status: Accepted
- Date: 2026-11-27

## Context

The results of the tidy scan (ADR 0036, ADR 0051) were a flat table: a category, the file found, the file kept and one size. On the user's server (702 findings, 206 duplicates) it was hard to read. Nothing said which file would go and which would stay, nor that the size was the space the deletion frees. Nothing said why one file was kept. The user was surprised by Game of Thrones S07: the 1080p episodes are kept and the 2160p copies offered for deletion. The scan keeps the file the library holds, whatever the two qualities. The user also wants to swap a pair (keep the file found and remove the other) and to set a finding aside for good.

Weighing the 206 duplicates with the decision engine, as if an indexer had offered the file found, gives a reason for each. For the 2160p episodes of S07, three are over 30 GiB, a size the profile forbids, and "Multi" does not prove the French the profile requires. Thirteen others would be taken as upgrades. Three files of a collection folder (`Marvel/Avengers (2012) …`) were taken for the film `Marvel (1969)`, because the name of the folder overrode the name of the file.

## Decision

- **Which file is kept does not change.** Shown both ways, the user chose that the file the library holds stays kept by default. Each finding that pairs two files now tells why one is kept (`keptBecause`):
  - `library_file`: the library holds it. The scan also weighs the file found against it with the decision engine and the profile of the version, as if an indexer offered it. `foundBetter` tells that the engine would take it as an upgrade, and `foundRejections` gives the typed reasons it would not (EA-04). This is advice: the default stays the library file.
  - `identical_copy`: the same name and the same size. The copy the library holds stays.
  - `larger`: two copies outside the library, or the same quality in two versions. The larger stays.
- **Both files are described** with their quality, the resolution their name gives, their languages, their format score and their size. The file found is read like a folder import reads it: its name, then its folders for what the name leaves out. Its score is counted with its size, as for a release of that size. A file the library holds keeps what the library recorded. For the engine's weighing only, a name that gives a resolution but no source counts as the lowest source of that resolution (HDTV), so a guess never makes it better than it is. A finding also gives the root folder of the kept file, the library file it is (`keptMediaFileId`), and the season, episode and title of the unit, so that the interface can group findings by title and season.
- **Inverting a pair** removes the kept file and keeps the file found.
  - Two copies outside the library, or the same quality in two versions: the kept file is deleted like any finding (with its `mediaFileId` when the library holds it).
  - A file the library holds: the deletion item names the library file (`mediaFileId`) and gets a `replacement`, the file found. It is checked first: the library file is where it is said to be and holds that unit alone, and the file found is a video on disk that the library does not hold. Then the replacement goes in three steps, safest first. (1) The file found is recorded as the file of the unit in that version, read as it was weighed. A name with a resolution and no source is recorded at the lowest source of that resolution, not as unknown, so that sorraa does not "upgrade" a 2160p file to the first accepted 720p. (2) The old file goes to the trash, or is deleted for good. (3) The file found is renamed by the naming templates (ADR 0037), as the user chose. If step 2 or 3 fails, the library still points at a file that exists, and the failure is reported. The history of the unit records the import. `Replaced` counts the replacements.
  - What a deletion resolves leaves the report of the latest scan. The deleted item goes, the finding that a replacement took in goes, and so does an identical-quality finding whose kept file was removed. A duplicate whose kept copy was removed outside the library becomes an orphan.
- **Ignored findings are kept in the database** (migration 0049, table `tidy_ignores`), one row per root folder, path and kind (file or folder), with the category and title shown when it was ignored and the time. A scan leaves out the findings that match one and counts them (`ignored`). Ignoring also takes the finding out of the latest report. `GET /library/tidy-ignores` lists them, newest first, by pages. `POST` adds some. `DELETE /library/tidy-ignores/{id}` removes one, and `DELETE /library/tidy-ignores` empties the list. A finding no longer ignored comes back at the next scan. Removing a root folder removes its ignored findings.
- **A film in a folder named after another title is no duplicate of it.** When the name of the file gives a year, the title found through its folder must be of that year, give or take one. A collection folder no longer turns every film it holds into a copy of the film it is named after.
- **The screen** puts each pair side by side, "Delete" against "Keep", with the reason under it. It groups findings by title, then by season, and gives, per finding, title and season, the space freed. The selection bar follows the Activity's (ADR 0039): delete, invert, ignore. A confirmation gives the total freed and describes each replacement. Sizes are written in the units of the language (Go, Mo).

## Consequences

- Each pair says, in the terms of the user's own profile, why the scan keeps what it keeps, and when it thinks the other file is better. Game of Thrones S07 reads "kept: the file found is over 30 GB per episode, a format the profile forbids".
- Replacing a library file is one click, verified, and leaves the library consistent. A failure halfway leaves the old file as a duplicate to tidy again, never a library pointing at nothing.
- An ignored finding survives restarts and new scans. It comes back only when it is no longer ignored, or when it moves (it is known by its path).
- The report items grow by additive fields only. `size` stays the size of the file found, which is what a deletion of the item frees.

## Alternatives considered

- **Letting the decision engine choose the kept file**, so that a better file found replaces the library's by default: shown to the user with its effect on their scan (13 replacements proposed), and declined. The library stays the default, and the engine's verdict is advice.
- **Replacing in place, without renaming**: declined by the user. The file found is renamed by the templates once it is the library's.
- **Ignoring by the content of the file** (a hash): reading tens of terabytes is what ADR 0036 avoids. A path is enough to set a finding aside.
- **Ignoring the pair rather than the file found**: a pair changes with each scan (another kept file, a new copy). The file found is what the user looks at and wants to stop seeing.
- **Keeping ignored findings in the settings table**: an unbounded list in one value, which could not be paged or cleaned up with the root folder.
