# 0078. An import of existing folders told by its summary

- Status: Accepted
- Date: 2026-12-17
- Builds on 0075 (a rename of the library told by its summary) and 0076 (a removal of tidy findings told by its summary).

## Context

The screen that imports existing folders brings a folder of a root folder into the library one request at a time; "import the titles recognised" sends one request per folder. Each file a folder brings wrote an `imported` event, and a person's service was told each: importing the folder of a series of 88 episodes was 88 messages on Discord, each with its poster. The user asked for one message with the details.

## Decision

- **The folders imported one after the other are one import.** The first folder that brings a file starts it; each folder that brings one adds to it and puts off its end; it is over 2 minutes (`ExistingImportQuiet`) after the last folder, or when the service stops. A folder that brings nothing adds nothing.
- **Its files are marked bulk**: a person's service is not told them, a machine still is, file by file. A file put back from the trash, registered by the same code, is told as before.
- **A new event `existing_imported`** is written once the import is over, with what it came to: the titles the files went to and how many of them were new to the library, the first five titles with the files each was given, the files, their size and their three most common qualities, the files of the folders left out, how long it took. Like `library_tidied` it is about no media, is not in the history a person reads, and is not a kind of event a webhook can be given.
- **A connection is given it when it is given `imported`.**
- **On Discord, Telegram and ntfy one message follows the import** through the follower of ADR 0075: sent once the first folder brought a file, changed as folders follow (titles and files so far), then the summary once over. The other services are told the summary alone.

## Consequences

- Importing a series of 88 episodes, or 30 folders in a row, is one message.
- The summary comes 2 minutes after the last folder: a person who imports a folder now and another in 5 minutes is told two imports.
- The import under way is kept in memory: a service stopped while folders follow tells what was imported so far as it stops.
