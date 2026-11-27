# 0055. At most so many automatic downloads per client

- Status: Accepted
- Date: 2026-11-27

## Context

Nothing bounded what sorraa hands a download client by itself. On the user's server on 2026-11-27 the queue held 427 grabs: 125 downloading at once, 29 queued in qBittorrent, 269 stalled. The scheduled search (30 units a pass, every 15 minutes), the feeds, the retries and the new episodes each take what they find, and qBittorrent answered in seconds or not at all (ADR 0050). Imports were already bounded, two at once (ADR 0054).

The live message of a grab (ADR 0053) was headed `Import · 3 %` while the release was downloading: the user read it as an import, looked for it among the imports of the activity and found none.

## Decision

- **Each download client has a limit of downloads under way** (`maxActiveDownloads`), 50 unless stated, 0 for none. Under way means handed to the client and not finished: sent, queued in the client, downloading. A stalled or paused download does not count: it holds no bandwidth, and a few hundred of them would otherwise stop every grab until they are dealt with.
- **At the limit, sorraa takes nothing by itself**, and that is no failure: `take` refuses with `core.ErrDownloadClientFull` before it fetches the torrent, and
  - a pass of the scheduled search stops, as when no indexer answers: the units left are not marked as searched and come at the next pass;
  - a pass of the feeds stops; what it leaves is found again by the scheduled search;
  - a search of a media, queued when it is added or asked for, stops where it is;
  - a retry or the search of a new episode takes nothing, and the unit, still wanted and never marked as searched, comes at the next pass of the scheduled search.
- **A release taken by hand is never refused**: picking it is the user's decision. It counts toward the limit like the others.
- **The scheduled search looks for what is missing before what it would upgrade**, across all the media, so that the places that free up go to what the library does not hold yet.
- **The queue says how full each client is**: its first page has, by client with a limit, the downloads under way and the limit (`downloads`), and the activity writes it beside the imports, with a word when the automatic grabs wait.
- **The live message says what happens**: `Téléchargement · 3 %` while the release downloads, `En attente d'import` once it is downloaded, in the orange of the imports as ADR 0053 has it. This replaces the `Import · 42 %` of ADR 0053.
- **In the activity, "waiting for import" is a stage of its own**: the downloads whose import waits for a place, another try, or a click are listed apart from the imports under way, and the segment of the queue that keeps the completed downloads is named after the waiting.

## Consequences

- With the server of 2026-11-27, 154 downloads under way (125 downloading, 29 queued) against 50: sorraa takes nothing by itself until a hundred of them finish or stall, and the user can raise the limit or set it to 0.
- A pass of the scheduled search asks the store how many downloads are under way before each unit: one indexed count per unit, against a call to every indexer.
- A stalled download frees its place: the stalled ones can still pile up, and dealing with them stays the job of giving up a grab and of the cleanup rules (ADR 0030).
- A retry no longer says which grab it follows when it comes back as a pass of the scheduled search.

## Alternatives considered

- **Counting the stalled downloads**: on the server of 2026-11-27 nothing would be taken until the user removed two hundred of them.
- **The queueing of qBittorrent** (maximum active downloads): it keeps the bandwidth to a few torrents but not their number in the client, the load ADR 0050 is about, and it is a setting sorraa cannot see.
- **A queue of releases waiting inside sorraa, sent once a place frees**: what was found would age while it waits, and the scheduled search finds the best release at the time the place is there.
- **Counting the size left instead of the downloads**: harder to read in the settings, and the load of the client is in torrents.
