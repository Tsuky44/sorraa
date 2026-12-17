# 0079. A folder of a title the library has says what it would bring

- Status: Accepted
- Date: 2026-12-17
- Builds on the import of existing folders (EF-32).

## Context

The screen that imports existing folders lists the folders of a root folder in which the library holds no file, and proposes the titles each may be. A proposed title the library has already was marked "already in the library". On the user's server every series listed so was a second folder: the library kept all the files of "Black Mirror" in "Black Mirror (2011)", and the folder "Black Mirror" beside it held copies. The user read the mark as "this folder is in the library" and could not tell why it was still to import. Importing such a folder registers nothing: every episode it holds is held already, and the folder stays listed.

## Decision

- **For each proposed title the library has, the listing tries the import without writing** (the dry run the rescan uses) and says what it would do: `FolderCandidate.preview` gives the folder most of the files of the title are in (`mediaFolder`), the files of the folder that give the title a film or an episode it lacks (`brings`), and those whose film or episode it holds already (`held`). A folder that cannot be read is listed without it.
- **A dry run counts what it leaves out as held**, as the import does.
- **The screen says it**: "already in the library, in “Black Mirror (2011)”", then "Importing adds 3 files it lacks; 12 it has already are left aside", or, when the folder brings nothing, "Nothing to import: its 12 videos are in the library already, this folder is a copy", with a link to the duplicates. Such a folder has a tab of its own ("Already there"), its import button is off, and "import the titles recognised" leaves it out.

## Consequences

- The listing reads the files of each folder whose title the library has: one more pass over that folder per page of the listing.
- What to do with a copy stays the user's: the duplicates screen finds it and removes it.
- The preview is of the title proposed; a title the user searches has none.
