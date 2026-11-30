# 0064. The message of a grab ends as a download, with the time it took

- Status: Accepted
- Date: 2026-11-30
- Builds on 0054 (since when a grab is in its status) and 0062 (three messages per grab). Replaces the part of 0062 that left the first message at what started it.

## Context

Once the import of a grab began, its first message went back to `Release prise` (or `Amélioration proposée`), with a full bar: read on its own, it told a release just taken, not a download that is over. It did not say how long the download took either.

Nothing kept when a download was complete. `status_since` is when the grab came to the status it has now: a short import, or one relaunched, has moved it by the time the message is changed.

## Decision

- **The first message ends as `Téléchargé`**, in the colour of the downloads, whatever it started as: what it replaces and what it brings are still in its fields.
- **It says `Temps mis`**, from the moment the release was taken until its download was complete, the wait at the client included. The wait for the import (`En attente d'import`) says it too.
- **`grabs.downloaded_at`** is set the first time a grab under way completes, and never moves. A grab that completes otherwise (an import relaunched, a grab followed again) does not set it: when it was downloaded is not known, and the message says no time.

## Consequences

- A download is seen complete when its client is asked, within 10 seconds for one that moves and 2 minutes for one that does not (ADR 0050): the time is that much longer at most while the service runs.
- The grabs downloaded before this have no time. The messages left before it stay as they are: they are no longer followed.

## Alternatives considered

- **`status_since`**: wrong as soon as the import moved the status, as above.
- **Keeping the time in `notification_live`**: a download imported within a pass would never be seen complete.
- **The completion date of the client**: the state a client gives of a download (`core.DownloadState`) holds none, so each connector would have to bring one; what sorraa saw is close enough for a message.
