# 0050. Following downloads at the pace they move

- Status: Accepted
- Date: 2026-11-27

## Context

The job `downloads.track` asked every download client, every 2 seconds, about every grab still under way, and recorded what it said one grab at a time, one transaction each. On the user's server on 2026-11-27, with 213 grabs under way in one qBittorrent (141 stalled, 61 downloading, 11 queued):

- a pass took 25 to 33 seconds instead of 2: qBittorrent took 3 to 12 seconds to answer for the 213 torrents, then the 213 transactions took 11 to 14 seconds, at 15 to 20 a second;
- while those transactions ran, every request of the API went from 80 ms to 2 to 6 seconds, and the interface cancelled some of them (`context canceled`);
- when qBittorrent did not answer, after its 30 seconds the next pass asked it again 2 seconds later, without end;
- each torrent handed over was looked for in the list of the client every half second for up to 8 seconds;
- the probing of the library (ADR 0046) read the 8,816 files of the library one after the other without a rest, on the disks qBittorrent downloads to, while the imports placed downloads of 10 to 80 GB there.

A stalled, queued or paused download does not change from one pass to the next: asking about it every 2 seconds is the same answer, read and written again. qBittorrent itself flips a download between `downloading` and `stalledDL` as peers come and go; sorraa followed it with a line of the log at the info level each time.

## Decision

- **A pass records what it learnt in one transaction** (`Store.UpdateGrabStates`), then acts on it: a failure blocks the release and looks for another, a completion queues the import, as before.
- **Each grab is asked about at the pace of its status** (`core.Grab.FollowDue`): every 10 seconds (`core.FollowMoving`) while it is sent or downloading, every 2 minutes (`core.FollowIdle`) while it is queued, stalled or paused. A grab never heard of is asked about at once. The job runs every 5 seconds (`TrackInterval`) and asks each client, in one call as before, about the grabs that are due only. When a grab was last heard of is the `updated_at` the pass records: nothing new is stored.
- **A client that does not answer is left alone a while**: 30 seconds after the first pass it stayed silent, doubled each pass it stays silent, up to 5 minutes. The first answer ends it. This pace is kept in memory: a restart asks at once.
- **A torrent handed over is looked for in the list of the client every second**, not every half second, for the same 8 seconds.
- **A flip between `downloading` and `stalled` is logged at the debug level**; any other change of status stays at the info level, with the status it left.
- **The probing of the library rests a second between two files** (`ProbePause`) and **gives way to the imports**: while one is under way, it looks again every 5 seconds (`ProbeYield`) before probing the next file. An import still probes the file it placed at once.

## Consequences

- A pass over a queue of hundreds is one commit, in milliseconds; the API no longer slows down while the downloads are followed.
- With the queue of 2026-11-27, a call asks about the 61 downloads every 10 seconds and about all 213 every 2 minutes, instead of the 213 at every pass.
- A stalled or queued download that starts again, or completes, is seen up to 2 minutes later, and its import starts up to 2 minutes later; a download removed from the client is seen missing when it is next asked about, up to 2 minutes later.
- The progress bars of a download move every 10 seconds instead of every 2.
- A first probing of a large library takes longer: 8,816 files take at least 2.5 hours more, and longer while imports run.
- How many torrents sorraa hands to a client at once is not bounded by this: that is a decision of its own.

## Alternatives considered

- **Writing only the grabs that changed**: `updated_at` is what tells when a grab is due again, and in one transaction writing every grab asked about costs next to nothing.
- **The incremental synchronisation of qBittorrent (`sync/maindata` with a `rid`)**: it answers what changed since the last call, but its first answer holds every torrent of the client, it keeps its state per session, and it is a call of one download client where the pace by status serves every kind.
- **A longer pace for every grab**: it would delay the progress and the completion of the downloads that move, to spare the client the ones that do not.
- **A shorter timeout for the calls of the tracking**: a client slow to answer (12 seconds on the user's server) would never be heard; the silence after a missed answer spares it without cutting it off.
