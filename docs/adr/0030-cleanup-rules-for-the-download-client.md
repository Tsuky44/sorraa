# 0030. Cleanup rules for the download client

- Status: Accepted
- Date: 2026-10-31

## Context

A seedbox that fills up has to be sorted by hand: the torrents that are old and idle go, the room comes back. EA-05 asks for cleanup rules. Two things make it more than a loop over a list. The disk to watch is the one of the download client, not the library of sorraa, and the client reports its free space itself. And the torrents are shared: cross-seed adds the same files again under other trackers, so removing the torrent that came first and not the others leaves torrents that seed nothing.

## Decision

- **A rule is a stored automation of one download client**: a free-space threshold, a target, how long a torrent has to be complete and idle, an interval, and the filters (categories to look at, tags that protect, tag that marks a cross-seed). Rules are shared and declared once (EA-01); `/api/v1/cleanup-rules`.
- **The free space is the client's** (`free_space_on_disk` of qBittorrent's `sync/maindata`), because sorraa may run on another machine than the seedbox. A client that does not answer makes the run fail, never delete.
- **The decision is a pure function of `core`** (`PlanCleanup`): free space, the torrents, the grabs to protect and the clock in, a plan out. It names, for each torrent that stays, why (`incomplete`, `recent`, `active`, `category`, `kept`, `pending_import`, `cross_seed_only`), so that a run is explained (EA-04).
- **Torrents that share files are one candidate.** They are grouped by the content path the client reports. The base of a group is its oldest torrent without the cross-seed tag; the filters judge the base alone. When the base goes, every torrent of its group goes with it, in one call, so that no torrent is left without its files. A group made of cross-seeds only is never a candidate. A group where one torrent carries a protecting tag, or belongs to a grab sorraa has not imported, stays whole.
- **Idlest first, until the target.** Candidates are sorted by last activity, oldest first, and taken until the free space plus what they free reaches the target. What a group frees is the size of its base: the files are shared.
- **Essai first** (EA-09). A new rule is a dry run: it records what it would remove and removes nothing, until its administrator turns it into a real one. The preview endpoint always acts as a dry run.
- **The queue runs it** (ADR 0013): a periodic job (one minute) queues a job for each enabled rule that is due, keyed by the rule, and records `lastRunAt` when it runs. Every run, dry or not, is a row of `cleanup_runs` (the last 30 of a rule are kept) with the removed torrents, so the history says what went and why.
- **Deleting goes through the client's own call** (`torrents/delete` with the files): sorraa never touches the seedbox's files itself. This is the first call of sorraa that removes a torrent; it is reached only through a rule or its explicit run.

## Consequences

- A rule deletes data for good, which the trash of the library does not cover; the dry run and the protection of un-imported grabs are the safety nets, and the plan is shown before a rule is made real.
- Cross-seeds whose files are elsewhere (a link directory) are not recognised as a group: they stay unless they share the content path of the base.
- The free space is the one of the default save path of the client.
- Only qBittorrent can be cleaned, as only qBittorrent is a download client (EF-21).

## Alternatives considered

- Reading the free space of a path with `fileops`: wrong volume as soon as the seedbox is another host.
- Judging every torrent of a group: a cross-seed that is still active would keep an idle base alive, and the base would never go.
- Letting the client's own share limits do it: they cannot see the free space nor the cross-seeds.
