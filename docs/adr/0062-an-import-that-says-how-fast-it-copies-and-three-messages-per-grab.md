# 0062. An import that says how fast it copies, and three messages per grab

- Status: Accepted
- Date: 2026-11-30
- Builds on 0016 (imports), 0053 (a message that follows its download), 0054 (where each grab stands) and 0057 (an import does not replace a file by a lesser one). Replaces the part of 0053 that made a grab one message from the moment it is taken to its import. What its first message is left at is replaced by 0064.

## Context

On the user's server on 2026-11-30, in `copy` mode, two season packs were being imported. The progress of an import (migration 0033) moved between two files only: a pack whose first episode weighs 9 GB said "0 of 93 GB" for more than five minutes, and a film says 0 % until it is done. Nothing told a slow copy from a stuck one, nor how fast it went.

The notifications said nothing either. The history had no line for an import that begins: the events of an import were written once all of its files were placed. On Discord, a grab was one message changed in place (ADR 0053), and a change alerts nobody: for a download that took three days, the import was told by changing a message three days up the channel.

Writing the events at the end had another effect: an import stopped half-way by a restart had placed files no event told, and the next try found them in the library, where they were no better than themselves and left out as "not an upgrade" (ADR 0057).

## Decision

### What an import is doing

- **A copy reports what it has written** to a `core.CopyWatch`, handed to `Place` and `PlaceFromRemote`: every 4 MiB for a file of this machine, at each write for a remote one, then once while the copy is flushed to disk. The kernel still does local copies.
- **The importer keeps in memory where each import it runs stands** (`core.ImportRun`): its step (`preparing`, `copying`, `flushing`, `finishing`), the file and how much of it is written, the speed over the last ten seconds, the time left at the pace of the last minute, and how long nothing was written. It is read when a grab is read, never stored, as `importJob` is (ADR 0054). What was already in the library when the import started takes no part in the speed.
- **`importProgress` carries it** while the import runs: `step`, `currentBytes`, `currentBytesDone`, `speed`, `etaSeconds`, `idleSeconds`. `bytesDone` then counts what is written of the file under way; `filesDone` still counts whole files.
- The interface reads the queue and the page of a media every 2 seconds while an import runs.

### An import that resumes

- **The event of a file is written as soon as the file is in the library**, before the next one is copied.
- **A file the grab placed already is not placed again**: the version holds it under the same grab, it is on disk and has its size. It counts as done, is not weighed against itself, and has no second event.

### Three messages per grab

On a service that can change a message it was sent, a grab is told by three messages, each a new one that alerts:

1. **the grab**: `Release prise`, or `Amélioration proposée` when it would replace a file held. It follows the download, and is left at "downloaded" once the import begins;
2. **the import**: `Import en cours · 42 %` with the bar, the bytes, the speed and the time left, changed at the pace of ADR 0053; it ends as `Importé` (in the colour of an upgrade when it replaced a file) with the time it took, or as `Import échoué`. An import relaunched after a failure is a new message; one that resumes after a restart goes on in the same;
3. **`Disponible`**, once the grab is imported. The end of a request for the same title is said in that message (who asked for it), not in a fourth: when it comes while the import runs, or within ten minutes of `Disponible`.

- **A new event `import_started`** is written when an import begins to place files. It is what starts the second message. It is not one of the kinds a webhook or a connection can be given: a webhook (MediaHub's included) is never sent it, and it is left out of `GET /events`. A connection is told of imports when it wants `imported` or `upgraded`.
- **`notification_live` gains the phase of its message** (`grab`, `import`, `available`) and the event of the request to say in the third: it still holds one row per connection and grab, the message being followed now.
- The services that cannot change a message are told as before: the grab, then each file imported.

## Consequences

- A grab of a season is three messages whatever the number of its episodes, on the services that follow.
- A grab that was no longer followed (it failed, then was followed again, ADR 0061) has its import told by one message.
- The speed shown moves in jerks: the system takes writes in memory, then puts them on disk. Hence the mean over ten seconds and the step `flushing`.
- A hard link or a move on the same volume writes nothing: its import goes from `preparing` to its end.
- A webhook with no list of events used to be sent any kind written in the history; it is now sent those it can be given.
- One more line per import in `events`.

## Alternatives considered

- **Saving the bytes written in the database**: a write every second per import, for what is worth nothing once the service stops.
- **Deleting the message and sending it again at the bottom of the channel**: what was said before is lost.
- **A third message for requests only**: an import nobody asked for would end without an alert, its second message being changed in place.
- **Starting the second message from the state of the importer, without an event**: an import shorter than a pass (15 s) would be missed, and the message would have no line of the history to be written from.
