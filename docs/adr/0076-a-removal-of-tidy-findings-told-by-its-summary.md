# 0076. A removal of tidy findings told by its summary

- Status: Accepted
- Date: 2026-12-16
- Builds on 0052 (a library file replaced by its duplicate) and 0075 (a removal of tidy findings run in the background, and a rename of the library told by its summary).

## Context

A removal of tidy findings that replaces library files by their duplicates (ADR 0052) writes, for each file replaced, a `renamed` event (the file found is named by the templates) and an `imported` event. A person's service was told both: replacing the 21 episodes of a season was 42 messages, each with its poster, while the items that are only removed (samples, orphans, empty folders) were not told at all. The user found it poor and asked for it to be told like a rename of the library (ADR 0075).

## Decision

- **The events written by a removal run are marked bulk** (`imported`, and the `renamed` of the rename it asks for, through `RenameRequest.Bulk`). As for a rename of the library, a person's service is not told them; a machine still is, file by file. A removal asked through `POST /library/tidy-deletions`, which answers once done and has no run, is told as before.
- **A new event `library_tidied`** is written once a removal run that went through an item is over, done or stopped, with what it came to: the items removed, those of them that replaced a library file and the first titles they belong to, the space freed, the items that failed and the first of them by name, whether they went to the trash, how long it took. Like `library_renamed` it is about no media, is not in the history a person reads, and is not a kind of event a webhook can be given.
- **A connection is given it when it is given `deleted` or `imported`**: the files of a removal would have been one or the other. No new event to choose.
- **On Discord, Telegram and ntfy one message follows the run**, sent once the first item is done and changed at each pass of the deliveries while it moves: the share, a bar, the items done out of how many and the time left, then the summary once over. The other services are told the summary alone.
- **The follower of ADR 0075 serves both runs**: a connection keeps one message per kind of run, so a rename and a removal under way at once are two messages, each followed to its end.

## Consequences

- A removal of a whole season is one message, which says what was replaced, what was freed and what failed, and the items only removed are told too.
- The message followed is kept in memory, like that of a rename: a service restarted while a removal runs tells its end in a new message.
- A connection given only `renamed` is no longer told the files a removal renamed; it was told them as a side effect of the replacement.
