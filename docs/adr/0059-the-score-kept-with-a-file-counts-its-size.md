# 0059. The score kept with a file counts its size

- Status: Accepted
- Date: 2026-11-30

## Context

A custom format can ask for a size, and a ladder of sizes gives each release one tier (ADR 0038). A release an indexer offers is weighed with the size the indexer gives. The file a version holds was not: the score kept with it when it came in (a grab imported, a folder registered, its name read again) was worked out from what its name says alone, its size left out.

So a release always scored the points of its size tier above the file held, whatever the two were. On the user's server on 2026-11-26 the scheduled search took, for two films, the very release the library already held: the tier was worth 150 points for one and 800 for the other, the profile asks for a gain of 50. Each download was 41 GB and 2 GB of a file that was there. Their imports then failed with `not_an_upgrade` (ADR 0057), the file that arrived being weighed without its size as well, which hid the cause: the two scores were equal and both wrong.

The score a file is shown with in its details (`currentFormatScore`, ADR 0046) did count the size, and differed from the one kept for that reason alone.

## Decision

- **The score kept with a file counts its size**, wherever it is worked out: the file of a grab when it is imported, a file of a folder when it is registered, a name read again (ADR 0047). The file an import weighs against the one held (ADR 0057) is weighed with its size too.
- **The scores kept before are completed once.** Each file says whether its score counts its size (`media_files.size_scored`); a file recorded from now on does. A job, at start then every day, gives each of the others what its size is worth by the profile of its version, that is the score of the file read as it is now with its size less the same without, and marks it. The rest of what the score holds is left as it is: what a name said when the file came in may no longer be in the name it has now.
- **A flag of the indexer still counts for the release alone** (ADR 0057): it is the indexer's, not the file's.

## Consequences

- A release of the same size as the file held, with the same name, gains nothing: it is no longer taken.
- A file whose size falls in a tier the profile scores has a higher score than before, once: a release that was "better" by its size tier alone no longer is.
- A grab taken before the upgrade and imported after is weighed again against the file held, whose score changed (ADR 0057): both then count their size.
- A release still scores the points of a flag (free of ratio) above the file it would become. Alone under the gain a profile asks for by default, it adds to a real gain that was just under it.
- The job does nothing once every file is marked: it reads the files left, of which there are none.

## Alternatives considered

- **Working out the score of the file held when a release is weighed**, from its name as it is now: a file renamed by the library, that came from no release, has lost what its first name said (a French variant, a codec, a group); its score would drop and releases no better than it would be taken.
- **Working the whole score out again for every file, once**: the same loss, for every file renamed.
- **A revision kept in the settings, as for the reading of names**: a file imported while the pass runs, or between a pass that failed and the next, would be given its size twice. The mark is kept with each file and set in the statement that adds the points.
- **Leaving the size out of what a release scores against a file held**: the tiers of a ladder of sizes exist to prefer a size; a release of a better size than the file held must be able to replace it.
