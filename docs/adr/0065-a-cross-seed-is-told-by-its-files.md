# 0065. A cross-seed is told by its files

- Status: Accepted
- Date: 2026-12-04
- Builds on 0030 (cleanup rules). Replaces its consequence that cross-seeds whose files are elsewhere are not recognised as a group.

## Context

A cleanup rule removes a torrent with its files, and the torrents that seed the same files with it, so that none is left without them. ADR 0030 tells those torrents by the content path the client reports. cross-seed in link mode (symlinks or hard links in a directory of its own, `/links`) gives each cross-seed another path, and often other names: the rule saw the cross-seed alone (`cross_seed_only`, never removed) and its base alone. Removing the base deleted the files the cross-seed's links point to, and left it seeding nothing on its tracker.

The full list of the client (`sync/maindata`) does not give the files of a torrent; `torrents/files` does, one torrent per call.

## Decision

- **A cross-seed goes with any torrent that holds a file of the exact size of one of its own**, from 64 MiB (`core.SharedFileMinBytes`): a video, not a text or an image that many releases have alike. Names are not compared: cross-seed matches files by size, and its links may rename them. Torrents with the same content path still go together, as before.
- **Only a torrent carrying the cross-seed tag ties groups by size.** Two torrents not marked as cross-seeds stay apart even when they hold files of the same size: they may be two copies, each with its own files, and one must not take the other with it.
- **The files are read only when they can matter**: when the rule is triggered (the room left is under its threshold) and a torrent carries the cross-seed tag. They are read one torrent at a time, 20 ms apart at least, and kept in memory by client and hash, as the files of a torrent never change; a torrent gone from the client is forgotten.
- **A torrent whose files cannot be read fails the run**, which removes nothing: a cross-seed the rule would not know of might lose its files.

## Consequences

- The first triggered run after a start reads the files of every torrent: about a minute for 3 000 torrents. The next ones read only the torrents added since.
- Two unrelated torrents with a large file of the same size to the byte, one of them tagged as a cross-seed, go together: unlikely, and the error removes a cross-seed, never leaves one without files.
- A cross-seed that is not tagged is still told by its path only.

## Alternatives considered

- **Resolving the links on the disk**: sorraa may run on another machine than the client, and the link directory is not among the paths it sees.
- **Comparing the whole list of files**: cross-seed's partial matching leaves out small files, and its links may rename them; a large file of the same size is the sign that holds.
- **Reading the files at every run**: thousands of calls an hour to a client that cross-seed already keeps busy.
