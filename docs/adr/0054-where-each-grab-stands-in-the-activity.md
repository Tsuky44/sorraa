# 0054. Where each grab stands in the activity

- Status: Accepted
- Date: 2026-11-27

## Context

The queue of the activity listed the grabs still followed in their download client, by status. On the user's server on 2026-11-27 it held 346 of them: 315 stalled, 18 queued, 13 downloading at about 1 kB/s. What it could not say:

- a download that completed left the queue for the tab of the ended grabs, with its import waiting, running or failed: the moment the user cares most about, the file there but not yet in the library, was out of sight;
- an import waits for a free place among the imports (two at once, a lane of the job queue), or for another try after an unexpected error: nothing told which, nor that no import was planned at all;
- the reason an import failed was an English sentence, the only thing the interface could show, with no way to tell a missing path mapping from a full disk;
- a stalled download said neither since when nothing arrives nor why: no source in the swarm, part of the file nowhere, or only the metadata still awaited;
- the pace of ADR 0050 asks about a stalled or queued download every 2 minutes, and nothing told when the client was last heard or will be asked again.

## Decision

- **The queue of the activity is everything not yet in the library and not given up**: the grabs followed in their client, those downloaded whose import waits or runs (`completed`), and those whose import failed (`import_failed`). `GET /grabs?tab=queue` lists them, `tab=ended` the others (imported, failed, missing). `active` and `ended` keep their meaning: they are what the tracking and the other clients of the API read.
- **No new status.** An import under way is a moment of `completed` (or of `import_failed` tried again): a status of its own would change what every reader of the statuses (notifications, availability, cleanup rules) has to know, for a state at most two grabs are in at once.
- **A grab says since when it is in its status** (`statusSince`): the store sets it whenever a write changes the status, so that no caller can forget it. Grabs recorded before this decision get it from when they were last heard of once ended, and have none while they are still followed, until their status next changes.
- **A grab carries what its client says of the swarm**: the sources connected and in the swarm, the peers connected, the share of the pieces available, the last time data moved (`seeds`, `swarmSeeds`, `peers`, `availability`, `lastActivityAt`), and the step of the client a status does not tell (`clientDetail`: `metadata`, `checking`, `allocating`, `moving`). qBittorrent gives them in the answer it already sends for the torrents asked about; a client that does not leaves them unknown.
- **A downloaded grab says where its import stands** (`importJob`), read from the job queue and the importer at the time of the request, never stored: `running` while the importer is on it, `waiting` while its job waits for a place, `retrying` after an unexpected error, with the attempts, the next try and the last error. None means no import is planned. The first page also says how many imports run and wait, and how many run at once (`imports`).
- **A failed import says why as a stable code** (`importFailure`: `path_not_found`, `no_matching_file`, `no_room`…), stored beside the message, so that a client can say it in its language and offer the action that fits.
- **A grab followed says when its client will next be asked about it** (`nextCheckAt`): when it was last heard of, plus the pace of its status, or later while the client is left alone after a missed answer.
- **The grab looked at is followed at every pass.** `GET /grabs/{grabId}?watch=true` reads one grab and has the tracking ask about it at every pass (5 seconds) for the next minute, whatever the pace of its status. It adds one torrent to the call the pass makes anyway; at most 20 grabs are watched at once.

## Consequences

- A completed download stays in the queue until it is imported, forgotten, or its failed import is dealt with: four imports that failed on 2026-11-26 for want of a path mapping sit at its head until then.
- A pass writes a few more columns of each grab it asks about, in the same transaction.
- The interface draws each grab as four steps (client, download, import, library) and counts the queue by stage; "import" is one count, split into "running" and "waiting" beside it.
- A row opened in the interface moves every 5 seconds instead of every 10 seconds or 2 minutes.
- What happened before the current status (when a download started, when it first stalled) is still not kept: only the current status has its date.

## Alternatives considered

- **A status `importing`**: filterable like the others, but every reader of the statuses would have to learn it, and an import that dies with the service would leave it behind.
- **Keeping the import in the ended grabs**: the tab the user does not watch is where the waiting would happen.
- **Asking the client at once when a grab is read**: every refresh of the interface would be a call to qBittorrent; a watched grab rides the pass that runs anyway.
- **Matching the English message of a failed import in the interface**: any change of wording would break it, and it would only ever be in English.
