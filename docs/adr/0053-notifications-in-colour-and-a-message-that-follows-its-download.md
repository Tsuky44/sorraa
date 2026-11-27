# 0053. Notifications in colour, and a message that follows its download

- Status: Accepted
- Date: 2026-11-27
- Builds on 0029 (the API MediaHub needs), 0039 (why a release was taken), 0043 (notifications follow the history) and 0050 (following downloads at the pace they move).

## Context

The notifications of ADR 0043 told every event in the same shape: a title that began with the event ("Release prise : …"), the release, and fields whose quality was its identifier (`webdl-2160p`). Six tones gave Discord its colour; a problem of health and its end had the same one, and the other services had no way to tell one event from another at a glance. What sorraa knows of a grab (why it was taken, its size, the file it replaces) never reached a message, the delivery did not read the detail of an event, and a message had no link to the title.

The person reading wants to follow a title along its way: asked for, taken, downloading, imported, available. sorraa did not know the first step: making a request wrote nothing in the history. It knew the last one only for MediaHub, as `request_changed`. A download in progress was a silence between "taken" and "imported".

## Decision

### A colour, a mark and a priority per event

Each event has a tone (`core.MessageTone`), and each service turns the tone into what it can show. The palette is that of sorraa's dark theme where sorraa has the colour, with four added at the same lightness.

| Event | Tone | Colour | Mark | ntfy (priority, tag) | Gotify | Pushover |
|---|---|---|---|---|---|---|
| `requested` | request | violet `#A78BFA` | 🟣 | 2, `purple_circle` | 3 | -1 |
| `grabbed` | grab | yellow `#F2C94C` | 🟡 | 2, `yellow_circle` | 3 | -1 |
| `imported` | import | orange `#F2994A` | 🟠 | 3, `orange_circle` | 5 | 0 |
| `request_changed`, served | available | green `#4CC38A` (`--success`) | 🟢 | 4, `green_circle` | 7 | 0 |
| `upgraded` | upgrade | blue `#7EA7F6` (`--info`) | 🔵 | 2, `large_blue_circle` | 3 | -1 |
| `download_failed`, `import_failed` | failure | red `#F4796D` (`--danger`) | 🔴 | 4, `red_circle` | 8 | 0 |
| `health_degraded` | health problem | pink `#F06BA8` | 🚨 | 4, `rotating_light` | 8 | 1 |
| `health_restored` | health restored | green `#4CC38A` | ✅ | 3, `white_check_mark` | 5 | 0 |
| `renamed` | rename | teal `#3FC6B1` (`--accent`) | ✏️ | 1, `pencil2` | 1 | -1 |
| `deleted` | delete | grey `#9DA1AA` (`--muted`) | 🗑️ | 2, `wastebasket` | 3 | -1 |
| test | test | white `#E9EAEC` | 🔔 | 3, `bell` | 5 | 0 |

- **Discord and Slack** show the colour (the embed, an attachment around the blocks). Discord sizes an embed to its text, so that two messages side by side had two widths: every embed now ends with a transparent image of 1200 by 2 pixels, wider than Discord draws an embed, which it scales to the widest it draws. The image goes with each message as its file (`files[0]`, `attachment://sorraa-width.png`), about a hundred bytes, since sorraa has no address Discord could fetch it from; a change of a message sends it again, a change keeping only the files it lists. **The e-mail** is HTML with a band of that colour, its text in a dark shade of the same hue, beside a plain-text part. **Telegram, Signal and Gotify** put the mark before the title. **Pushover** colours the event in its application (`<font color>`) and puts the mark before the title. **ntfy** is given the tag, which it shows as the emoji before the title, beside the tags of the connection.
- **The priorities above are those of a connection left at its default** (ntfy 3, Gotify 5, Pushover 0); a connection set higher or lower shifts the whole column by as much, within the bounds of the service. On ntfy a failure or a problem of health stays at 4 at least, as before.
- The interface shows the colour of each event where events are chosen, and its legend.

### What a message says

- **The event, then what it is about**: a headline (`Release prise`), the title of the media with its year for a film and its episode (`Daredevil : Born Again S01E05`) or season, the title of the episode, the release. A service that shows one title joins them: `Release prise · Daredevil : Born Again S01E05`.
- **Fields**: the quality as people write it (`WEBDL-2160p`), the size, the indexer and the client; for a grab, why it was taken (what started it, its rank among the releases weighed, what it brings over the file held, ADR 0039); for an upgrade, the file it replaces and what it brings; for a failure, its reason and what it led to (blocklist, another search); for the health, the problems in words, not their codes.
- **A link**: a service of a person gets a field `sorraaUrl`, the address its owner opens sorraa at. When it is given the title links to the page of the media (`/media/{id}`); otherwise to the title on TMDb.
- **The detail of an event keeps the size and the grab of its release**, beside the choice, the replacement and the failure (ADR 0039): two keys of the JSON of `events.detail`, written from now on by every event a grab writes. Older events have neither.
- The delivery reads that detail, and the name of the person who made the request an event is about.

### Requests, for a person

- **A new event `requested`** is written in the history when a request is made, in the transaction that records it, with the request it is about. Like `request_changed` (ADR 0029) it is left out of `GET /events` and of the history of a media; webhooks can be given it, MediaHub's included: the contract grows by one value.
- **A person can be told `requested` ("Demandé") and `request_changed` ("Disponible")**. A person is told a change of a request only when the request is wholly served (`available`): the other changes are for a companion. The generic webhook is still given every change.

### A message that follows its download

- **Discord, Telegram and ntfy can change a message they were sent** (Discord's `PATCH …/messages/{id}` after `?wait=true`, Telegram's `editMessageText` and `editMessageCaption`, ntfy's `sequence_id`). On them a grab is one message that changes as its download moves: yellow when the release is taken, orange `Import · 42 %` with a bar, the size done and the time left while it downloads, then `Importé` (blue `Amélioré` for an upgrade) or red when it fails. Each such service has a field `live`, on by default for Discord and Telegram, off for ntfy, whose older servers send a new notification for each change.
- **A message followed is a row of `notification_live`**: the connection, the grab, what the service knows the message by, the event that started it, what it last showed and how many files were imported. The delivery pass (15 s) changes it when its stage changes, when the download moved by 5 points or more, or a minute after any other move; at most four changes per connection and pass, the longest unchanged first, which keeps under the limits of the services.
- **The events of a grab followed are folded into its message**: its imports and failures change the message instead of sending another. The row is removed once the grab is over (imported or failed), after seven days, when its grab is gone, or when the service says the message no longer exists.
- Slack, Signal, Gotify, Pushover and the e-mail cannot change a message: they are told the grab and its import as before.

## Consequences

- Up to four more calls per pass and connection while downloads are in progress, on the services that follow them.
- A message followed does not alert again as it changes (an edit on Discord and Telegram; ntfy is sent the changes at priority 2 at most, a failure at 4 at least).
- The width Discord draws an embed at is not documented: the image is the known way to make it even, to be seen on a real channel.
- A grab made before this version, or a connection that did not want the grab, is told as before: one message per event.
- `GET /events` and the history of a media stay as they were.

## Alternatives considered

- **Six tones, as before**: a person tells neither a problem of health from its end nor an import from its upgrade.
- **Telling a person every change of a request**: a grab, then the start of a download and every season served are already said by their own events.
- **A message per stage of the download**: a channel fills with the progress of each release.
- **A column per size and grab in `events`**: the detail already holds what an event keeps of what happened, and a migration of the whole history for two values is not needed.
- **A global setting for the address of sorraa**: no place holds settings of the whole installation for notifications yet; a field per connection lets each one choose the address its reader can open.
