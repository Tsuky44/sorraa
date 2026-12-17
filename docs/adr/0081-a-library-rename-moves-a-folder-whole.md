# 0081. A library rename moves a folder whole

- Status: Accepted
- Date: 2026-12-17
- Builds on 0037 (bulk library renaming) and 0074 (a rename run can be stopped).

## Context

A library rename (ADR 0037) moved each file the library holds, one by one, to the path the templates give it, and then removed the folders it left empty. A series imported from its existing folder ("Attack on Titan/Season 04/…") was renamed into a folder made for it ("L'Attaque des Titans (2013)/Saison 04/…"), its episodes moved there one after the other. What the library does not hold stayed behind: the `.nfo`, the posters, the subtitles, the `.chapters`, the credits. The old folder was then not empty and stayed beside the new one. The user saw a second folder made and the files copied into it, and asked that the folder be renamed instead.

## Decision

- **A folder is renamed whole when everything the library holds under it goes to one other folder.** For a run that renames, before any file: a folder of a file being renamed (the folder of the series or the film, then that of the season) is given the name of the folder at the same depth of where the file goes, when
  - the folders above it are already those of where the file goes;
  - each file the library holds under it, of any title, is renamed by this run and goes under that same other folder;
  - that other folder is not on the disk (or is the same folder under other letter case);
  - neither is hidden (a name that starts with a dot, such as the trash).
- **The folder is moved by one rename on the disk** (`fileops.Files.RenameFolder`, journaled as a move), then the paths of all the files of the library under it are changed in one transaction. What the folder holds goes with it.
- **The files are then renamed one by one as before**, from where they now are: a file whose name does not change is renamed already.
- **A folder that cannot be renamed so is left to the files**: one that holds a file the run does not rename (unchecked, missing, in conflict, of another title not renamed), whose files go to two folders, whose new name is a folder already there, or whose rename the disk refuses (another disk, a share that does not allow it). Its files move one by one as before, and what is left stays in it.
- **A stop** (ADR 0074) is looked at between two folders, as between two files. A file a folder brought to where it goes counts as renamed even when the run is stopped after.

## Consequences

- Renaming a series imported from another manager keeps its folder, with all it holds, under its new name: no second folder, nothing left behind.
- A file renamed in the folder keeps its old name for the files beside it named after it (subtitles named like the episode): they move with the folder, not with the file.
- A service stopped between the rename of a folder and the write of the new paths leaves the files where the library does not look, as a stop between the rename of a file and its write did: the health check finds them missing and a rescan finds them again.
- One more question to the database per folder: how many files the library holds under it.

## Alternatives considered

- **Moving the other files of the folder with each video** (subtitles, `.nfo`): a list of kinds of files to keep up, and the old folder stays when it holds anything else.
- **Removing the old folder once its videos moved**: deletes what the user kept there.
- **Renaming only the folder of the title, never that of a season**: "Season 04" to "Saison 04" would still leave its subtitles behind.
