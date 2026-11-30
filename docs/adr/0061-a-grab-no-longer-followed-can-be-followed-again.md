# 0061. A grab no longer followed can be followed again

- Status: Accepted
- Date: 2026-11-30

## Context

A grab that fails, or that its client stops listing, comes to its end: its release goes on the blocklist, another one is looked for, and its download is never asked about again. The download itself stays in the client (ADR 0030, ADR 0039): only a cleanup rule removes one.

Nothing brought such a grab back. On the user's server on 2026-11-28 the disk filled up and qBittorrent stopped 86 torrents on an error; each was taken for a failed release. ADR 0058 made that state a pause from then on, and left the grabs already failed as they were. Two days later 60 of those torrents were still in the client, most of them incomplete, with 1 088 GB left to download between them: whatever the client did with them, sorraa would never import one. The same holds for a grab given up on by hand by mistake, and for one that went missing while its client was being restarted.

The only way back was to take the release again from a search: a second torrent of the same content, when the indexer still offers it.

## Decision

- **A grab that failed or went missing can be followed again** (`follow`, among the actions on many grabs of ADR 0039). Its client is asked about its download there and then:
  - the client still lists it: the grab is what the client says of it, as any grab followed is; complete, its import is queued; what the grab put on the blocklist is taken off;
  - the client no longer lists it, or reports it failed: nothing changes and the answer says so (`download_not_in_client`, `grab_not_followable`).
- **Not while another grab is under way for the same film, season or episode**: two downloads of one unit end in an import refused (ADR 0057). The answer says so (`grab_under_way`); the other grab is given up on or forgotten first.
- **It is the user's decision, as a grab by hand is**: the limit of downloads of the client (ADR 0055) does not count against it.
- **What the failure led to and cannot be taken back stays**: the search that was made again, the pause of an upgrade, the event of the failure in the history. No event is added: the grab is back in the queue and says where it stands.

## Consequences

- A download a client stopped for a reason that was not the release's (a full disk, a restart) is imported once it completes, with no second download.
- A grab followed again and still dead in its client stalls, and fails as any stalled grab does: it is then on the blocklist again.
- The Activity offers it on the grabs that ended, for those failed or missing among the ones selected.

## Alternatives considered

- **Following again by itself any failed grab the client still lists**: a release that failed for good would never be given up on; whether the cause was the release's is for the user to say.
- **Several passes before a grab goes missing**: it would have spared none of the grabs above, which were failed, not missing; a grab the client lists again is brought back by this action.
- **An endpoint of its own for one grab**: the batch does one grab as well as many, as `unblock` already is a batch alone.
- **An event "followed again"**: one more kind for the notifications, the webhooks and the filters of the history to know, for what the queue already shows.
