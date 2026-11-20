# Simulation bench

A set of release names replayed against several quality profiles and several
situations (nothing held, a file held…). What the decision engine concludes for
each is kept in `golden.txt`. `TestSimulation` (`internal/app/simulation_test.go`)
replays everything and fails on the first lines that moved, so that a change of
`core.Decide`, of the parser or of a profile cannot shift a decision unseen.

```
go test ./internal/app -run TestSimulation
```

## Files

| File | Holds |
| --- | --- |
| `releases.txt` | The release names, one per line. |
| `profiles.txt` | The custom formats, then the quality profiles. |
| `situations.txt` | What a version holds when a release is weighed. |
| `golden.txt` | The snapshot. Written by the test, never by hand. |
| `ranking.txt` | Whole searches: several releases, with what the indexer says of each (seeders, size, priority, usenet). |
| `ranking-golden.txt` | The snapshot of the ranking, written by `TestSimulationRanking`. |

Every release is weighed against every profile in every situation: the snapshot
has one block per (profile, situation) and one line per release:

```
Silver.Harbor.2019.1080p.WEB-DL.DDP5.1.H.264-GROUPC => UPGRADE quality="webdl-1080p" rank=2/4 because=…
```

`ACCEPT`, `UPGRADE` (accepted and replaces a held file) or `REJECT`, then the
quality read in the name, its rank in the profile, the language and the score
when they count, the revision of a proper or a repack, and every reason of a
rejection (`because=`).

## The ranking

`TestSimulationRanking` (`simulation_ranking_test.go`) replays each search of
`ranking.txt` against a profile of `profiles.txt` and writes its releases in the
order a search returns them (`core.CompareDecisions`, then the most seeded),
with what ranked them within their quality (ADR 0034): `health=` (dead, weak,
healthy), `size=near|far(measured/ideal MB per minute)`, `indexer=` (its
priority), `usenet`, and `after-episodes` for a season pack weighed for one
episode. The header of a search may give the length of the content
(`minutes=`) and the episode wanted (`episode=2x5`). The same `-update` flag
takes both snapshots.
## Searches

The sections "Searches: …" of `releases.txt` hold what a search returns for one
wish: a film, an episode, a season, each with the competing releases of French
trackers (MULTi, VFF, VFQ, TRUEFRENCH, VOSTFR, remux, packs, a bad group). The
`french-4k-multi` profile and the situations holding a French file are made
for them. Read the block of a profile and its situation to see which of the
competitors the engine takes, upgrades with or refuses.

## Add a case

1. **A release name.** Append it to `releases.txt`, under the heading that fits.
   Use a name with the shape of a real one and an **invented** title and group:
   the fixtures are public. A title that is not yet in the list of
   `TestSimulationFixturesAreAnonymous` is refused until it is added there, which
   is the moment to check it is not a real one.
2. **A profile.** Add a block to `profiles.txt` (the header of the file lists the
   keys). A custom format is declared once, above the profiles, and a profile
   scores it with `score: <format> = <points>`.
3. **A situation.** Add a line to `situations.txt`: `nothing`, or the quality
   held with `rev=`, `lang=` (`fr+en`), `score=` and `original=` (the language
   the title was made in).
4. **Take the snapshot.**

   ```
   go test ./internal/app -run TestSimulation -update
   ```

5. **Read the diff of `golden.txt`.** A new release or profile adds lines, and
   only those: if an existing line moved, the engine did, and that has to be
   intended.

## A decision moved

The test prints the first lines that differ (`snapshot:` is what was agreed,
`now:` what the engine says). If the change is wanted, take the snapshot again
and say in the commit which decisions moved and why. If it is not, it is a
regression: fix the engine, not the snapshot.

## What the bench does not cover

It weighs a release for a known title and unit. It does not check that a release
is for the right title or episode (`core.Wanted`, `LibraryIndex`, see
`internal/core/numbering_test.go`).
