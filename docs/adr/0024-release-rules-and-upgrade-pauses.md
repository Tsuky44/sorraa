# 0024. Release rules, season pack upgrades and upgrade pauses

- Status: Accepted
- Date: 2026-10-23

## Context

The engine compared a release with what a version holds for one unit. A season pack was ignored as soon as one episode of the season was held, so a library that grew episode by episode could never move to a better pack. Nothing looked at the size or the health of a release (a 90 MB "1080p" or a torrent with no seeder was as good as any), and a failed or pointless upgrade was tried again at once, for ever.

## Decision

- **A season pack is weighed against the held episodes one by one** (`Target.HeldEpisodes`). It is taken when at least `packUpgradeMinEpisodes` of them improve and none loses a wanted language. The decision lists a verdict per episode (`Decision.Episodes`), so the explanation says what each episode gains or why it stays. A season with fewer episodes held than the threshold is left to the releases of its episodes.
- **Release rules belong to the quality profile**, kept as one JSON document (`quality_profiles.release_rules`): size limits per quality in MB per minute of content, a floor of seeders, the rejection of releases too small for their announced quality, the pack threshold, and the length of the upgrade pause. They are read and written together and never queried alone, hence a document and not columns. Migrated profiles get the defaults (2 episodes, 24 hours, nothing else).
- **The length of the content comes from the metadata** (`media.runtime_minutes`, from TMDb). Without it, the size rules are skipped; the seeders rule needs no length. A release that does not tell its seeders passes.
- **Six new stable rejection reasons**: `size_too_small`, `size_too_large`, `undersized_for_quality`, `seeders_too_low`, `pack_not_enough_upgrades`, `upgrade_paused`.
- **A unit rests after an upgrade went wrong** (`upgrade_pauses`, by media, unit and version): when its download failed, its import failed, or the upgrade was imported but stayed in the same quality (marginal). Only the moment and the reason are stored; the engine works the end out from the profile (`upgradePauseHours`, 0 for none), so changing the rule applies at once. The pause holds back **replacing** only: a unit that holds nothing is never paused. The interactive search still lists the releases, with the reason `upgrade_paused` and the date it ends.
- **The old file is let go only after the new one is verified.** The import checks that the placed file is there and as big as its source. When a file of the same name had to make room first, it comes back from the trash if the new one does not hold (`fileops.Restore`, journaled).

## Consequences

- A pack that replaces the files of several episodes imports through the existing per-file path; a pack with some episodes of another quality is not split.
- `upgrade_pauses` rows are never purged; they weigh nothing once their end has passed and vanish with the media.
- Size limits are per quality, not per media; a per-media override and limits per GB are not there yet.

## Alternatives considered

- One column per rule: more migrations for values that are only ever used together.
- Pausing every failed unit, held or not: a first download that fails should be retried through the blocklist as before (EF-15, EF-23).
- Storing the end of the pause: a changed profile would not apply to pauses already running.
