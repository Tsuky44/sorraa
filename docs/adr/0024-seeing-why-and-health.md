# 0024. Seeing why: remembered decisions, wanted lists and health

- Status: Accepted
- Date: 2026-10-23

## Context

The engine already produces every reason a release is refused (EA-04), but only a search made by hand shows them: after an automatic search that found nothing to take, the history says "no release the profile accepts was found" and nothing more. A person cannot tell why a film is still missing, what is missing, or whether the installation is able to find anything at all (an indexer that fails, a download client that is down, a disk that is full, files that are gone).

## Decision

- **The last decision of the engine is remembered per unit** (`unit_decisions`, one row per media and unit, replaced by each search). `app.Decisions` stands in front of the releases that the automatic searches use (`FoundReleases`), so that `Grabs` is untouched: after each search it stores how it ended (`accepted`, `rejected`, `nothing_found`), how many releases were weighed and the release that came closest to being taken, with its whole `Decision`. "Closest" is the fewest reasons against, a wrong title, year or unit weighing ten times more than any other reason (`Decision.Distance`). A search made by hand is not remembered: it is a conversation of its own and already shows everything. `GET /media/{id}/units/{unitId}/decision` answers with the state of the unit, that conclusion, and when the queued search runs if one is (the job queue is the source: nothing else knows the next attempt). An episode that has no decision of its own falls back to the one of its season.
- **Reasons, outcomes and health codes are open sets.** The API documents their values, a client must accept others, and the interface translates what it knows and writes the code out as words otherwise (`describe`, `humanize`), so that a reason added by a later phase shows up without a change to the screen.
- **The wanted lists are queries, not state.** `GET /wanted/missing` and `/wanted/cutoff-unmet` read the units (monitored, released, no file held for the version; or a file below the cutoff of the profile that applies to its version), one line per version, filtered by kind, media, quality profile and release date, with a keyset cursor. The cutoff is a rule of the profile, which lives in `core`: the store lists held files by file identifier and the use case keeps those under their cutoff, scanning a bounded number of files per call (a page may come back short with a cursor). "Search now" is the existing `POST /media/{id}/searches` (`QueueSearch`); it looks for what the media is missing, so for the cutoff list it only does something once automatic searches also look for upgrades.
- **Health is a check that runs by itself and a snapshot** (`health_issues`). A job every five minutes runs checks, each a small `HealthCheck`: indexers (how they answered their last real search, recorded by `IndexerWatch`, because asking each one on a timer would spend the calls its limits allow; one not asked since the start keeps its verdict), download clients (a login each), root folders (reachable; less than 5 GiB available on the volume, read through the same `Files.Free` as the space guard), files (library files gone from disk — a warning; videos under a root folder that belong to no media — information only, since a root folder often holds media yet to be imported; at most once an hour). Problems carry a stable `code`, a severity (`error`, `warning`, `info`), a subject and the moment they were first seen. The installation is `degraded` as soon as one problem is more than information. `GET /system-health` reads the snapshot; `POST /system-health/checks` checks now. The menu shows a dot with the count; the System screen lists the problems.
- **The history is the outbox here too** (ADR 0020). A change of health is an event of the history: `health_degraded` when a problem that degrades appears (the message names the new ones) and `health_restored` when none is left. Webhooks are told by the delivery they already have; nothing calls them. For this `events.media_id` becomes nullable (an event about no media), the history of media does not list those events, and a delivery carries no `media` and no `requests` for them. A webhook that lists the events it wants can ask for the two new kinds.

## Consequences

- A restart forgets how the indexers answered; they keep their last verdict until they are asked again (the feeds are read every 15 minutes).
- Each automatic search writes one row per unit searched; they go with their media.
- A check that cannot run (database error) changes nothing and tells no webhook; a webhook receiver sees each new problem once, at least once.
- The files check reads every file path of the library and walks every root folder once an hour; for very large libraries the walk is bounded (200 000 videos) and says "at least".
- Phases that add reasons, states or checks add values and `HealthCheck`s; none changes the lists.

## Alternatives considered

- Computing the decision when the screen opens: it asks every indexer again, spends their limits, and cannot answer for a search that happened yesterday.
- Probing each indexer on a timer: it uses up the daily limits that real searches need.
- A dedicated delivery path for health to the webhooks: a second outbox next to the history, with its own cursor to keep in step.
- Listing the units of a library in memory to find the missing ones: it loads every media for a page of fifty lines.
