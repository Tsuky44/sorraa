# 0039. Why a release was taken is kept with it, and the activity acts on many

- Status: Accepted
- Date: 2026-11-26

## Context

The engine explains every release it weighs (EA-04), but only a search made by hand shows it, and ADR 0024 keeps the last conclusion per unit only. Once a release is taken, the history says "indexer → client" and nothing more: a grab that follows a failure, a grab from a feed and an upgrade read the same. Nothing says what the profile asked for, which formats scored, what the release replaced, or what the other releases lacked. An import that replaces a file does not say what it gained either.

The activity screen acts on one grab at a time, and its only action on a download under way is to give up on it, which puts the release on the blocklist and searches again. Giving up on many downloads (136 in one evening) took as many calls, each with a blocklist entry and a search nobody wanted. Nothing ended can be removed: grabs, events and blocked releases pile up.

## Decision

### The choice of a grab

- **A grab keeps its choice** (`core.Choice`, column `grabs.choice`, JSON): what started it (`manual`, `search`, `retry` with the grab whose failure it follows, `feed`, `scheduled`, `feed_gap`, `new_unit`); the whole `Decision` of the release taken; the terms of the profile at that moment (name, cutoff, least score, score cutoff, least gain, whether upgrades are allowed); the file held for the unit, if any; what replacing it gains; how many releases were weighed and how many accepted; and up to three others.
- **The others are the two that came next and the closest refused one**, in the order of the engine: an accepted one says the criterion that put it after (`core.RankedBy`, which follows `CompareDecisions`, then the seeders and the age the search sorts by); a refused one keeps its reasons. A feed keeps only accepted releases, so its others are accepted ones of the same unit.
- **The choice is written when the grab is made, and never again.** A profile changed afterwards does not change what was decided then.
- **What replacing a file gains is a function of the profile** (`QualityProfile.Gains(from, to, original language)`): a wanted language, more audio tracks, a better quality, a better score of the formats, a better revision. They are stable codes, an open set, as the reasons of a rejection are.

### The history

- **An event keeps its detail** (column `events.detail`, JSON, one key per kind of detail): `choice` for a grab, the same as the grab's, so that the history keeps it after the grab is removed; `replacement` for an import or an upgrade (the file placed and the one it replaced, as quality, languages, score and revision, and the gains); `failure` for a download that failed (whether its release went on the blocklist and another one was looked for).
- Events and grabs recorded before this change have no detail and read as they did.

### Acting on many

- **Giving up on a grab takes two options**, the release on the blocklist and another one looked for, both on by default, which is the behaviour of today. `POST /grabs/{id}/fail` takes them in an optional body.
- **A grab can be forgotten** (`DELETE /grabs/{id}`): the row goes, the download stays in its client. Under way, it leaves the queue with no failure, no blocklist and no search; ended, it leaves the activity. A grab whose import is under way cannot be forgotten. Its events stay in the history.
- **One call acts on up to 200 grabs** (`POST /grab-actions`): give up (with the two options), forget, import again, take their releases off the blocklist. Each grab is done on its own and answered on its own (done, or skipped with the stable code of the problem): one that cannot be done does not stop the others.
- **Events and blocked releases are removed for good**, one (`DELETE /events/{id}`, `DELETE /blocked-releases/{id}`) or up to 200 at once (`POST /event-deletions`, `POST /blocked-release-deletions`).

### Not decided here

- Removing a torrent from its download client stays the job of the cleanup rules (ADR 0030). Doing it from the activity is a decision of its own.

## Consequences

- One migration adds the two columns, empty by default; nothing existing is rewritten.
- A grab and its event carry the same choice: a few kilobytes per grab, written once.
- An event removed before a webhook was told of it is never told (ADR 0020): the history is the outbox.
- A forgotten grab no longer protects its download from the cleanup rules, which keep the downloads of grabs not yet imported (ADR 0030): forgetting it says sorraa no longer cares for it. The unit it was for is no longer busy, so a later search may take a release for it again, the same one included, since nothing blocked it.
- The API stays additive (ADR 0007): new optional fields and new routes.

## Alternatives considered

- **Working the choice out again when the screen opens**: the indexers no longer offer the same releases, the profile may have changed, and it would spend the limits of the indexers.
- **The choice on the event alone, the grab pointing to it**: removing events would empty the activity of its explanations, and the activity would have to read the history for each grab.
- **A table of the releases weighed**: every release of every automatic search kept for ever, for three that explain the choice.
- **Bulk actions done by the interface, one call per grab**: what took an evening by hand would still be hundreds of calls, and their failures would be scattered.
