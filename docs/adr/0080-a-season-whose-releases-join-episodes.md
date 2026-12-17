# 0080. A season whose releases join episodes is read by the join it shows

- Status: Accepted
- Date: 2026-12-17
- Builds on 0069 (the episode order drives names and webhooks) and 0070 (the seasons of a series are those of its order); serves EF-05 (special series).

## Context

TMDb lists "Spidey and His Amazing Friends" by its segments: every airing of 24 minutes is two episodes of 12, so its season 2 has 58 episodes. Its releases follow the platform, where an episode is an airing: the season pack has 29 files of 24 minutes, `S02E01` to `S02E29`, and `S02E02` holds the TMDb episodes 3 and 4. No episode group helps: the "Disney+" group of TMDb lists the 58 segments too.

sorraa reads a release number as one episode of the order. It put `S02E02` on episode 2, named it so, and saw episodes 30 to 58 as missing. On the user's server that made every season of the series wrong: the files are labelled one airing off from the second, half the episodes are searched for ever, older files that hold the same airings stay beside the pack, and the pack, weighed against those older files, is grabbed again after it was imported and fails its import ("not better") every day.

Most series are numbered alike by TMDb and by their releases. Whatever reads this case must leave them as they are.

## Decision

- **A season of a series can be joined**: its releases number one episode for `per` consecutive episodes of the order the series follows (2 to 4). The join is kept per media and per season of that order. A season with no join reads as before; nothing is joined by default.
- **A joined season is read by its join everywhere a release number meets an episode**:
  - a file or a release numbered `n` in it holds the episodes `per×(n−1)+1` to `per×n`: one file of several episodes, one row per episode as before;
  - the search for an episode of it names the release episode it is in (episode 4 of a season joined by 2 is `S02E02`);
  - file names, webhooks and notifications keep the numbers of the order (`S02E03-E04`, in the multi-episode style of the naming settings): that is the numbering media servers read from TMDb.
- **sorraa joins a season on evidence, never by itself without it.** All of these must hold:
  - **numbering**: the episode numbers a season pack gives (`SxxEyy`) run up to `n`, with at least half of 1 to `n` and at least 3 of them, and the season has exactly `per×n` episodes;
  - **air dates**: each run of `per` episodes shares one known release date, and at least half of the release dates of the season hold exactly `per` episodes. A weekly series has one episode per date; a season put out at once has one date for all: neither is joined;
  - **length, when known**: the files last `per` times the episode length of the source, within a quarter. A file as long as one episode refutes the join.
- **Where the evidence comes from**:
  - **a download being imported** (a grab, the import of existing folders): the join found is recorded and the files are read by it at once, so the first pack of such a series lands right. A dry run reads them by it without recording it.
  - **the files held**: the files that came from one season pack are its evidence. The join is then proposed on the page of the series, with what applying it changes; the user applies it.
- **A join the user takes back** is recorded with `per` 1: the season keeps its numbering and is never joined again by evidence. Taking a join back does not move files back.
- **Applying a join relinks the files a version holds for the season**:
  - a file from a season pack, held for episode `n`, holds the run `n` (its number was the release one);
  - a file held for the first episode of a run, that lasts the run, holds the run;
  - a file that already holds a run stays on it;
  - any other file is not understood: while one is there, nothing of the season moves, and the page names it for the user to remove or rename;
  - when several files are meant for one run, the best stays: the higher quality of the profile, then the higher format score, then the one from a season pack, then the latest imported. The others go to the trash of their root folder, as a file removed by hand does (ADR 0031), and the history says it.
  - file names change only through the renaming (ADR 0069), which the page proposes once the files are relinked.
- **API**: `GET /media/{id}/episode-joins` lists the seasons with a join, recorded or proposed, and for each what applying it does (the files relinked, the duplicates sent to the trash, the files left). `PUT /media/{id}/episode-joins/{season}` records `per` and, with `relink`, applies it.

## Consequences

- On the user's server the four seasons of Spidey are proposed for a join by 2. Applying it links every file to its two episodes, sends 14 older files of season 2 to the trash, and leaves nothing missing to search for. The pack is no longer an upgrade of anything, so it is not grabbed again.
- A series that airs two whole episodes a night, imported from a pack that holds exactly half its season, would be joined at import, where no length is known yet. The page shows the join; the user takes it back.
- A season whose runs are not even (a double episode counted once among segments) is not joined: its numbers do not divide.
- Specials and seasons of absolute numbering are never joined.

## Alternatives considered

- **A setting for every series.** Most series match their releases; a global switch would break them, and a manual one per series leaves the user to find the cases.
- **Deriving the join afresh on each read, without recording it.** The evidence can go (a file replaced, a file removed), and a season with no file yet has none, while its searches need the join.
- **Another episode group of TMDb.** A group reorders the episodes of the source and cannot merge two into one; the "Disney+" group of Spidey has the 58 segments.
- **Applying the join to the files held without asking.** It sends files to the trash; that stays the user's call, as for any removal.
