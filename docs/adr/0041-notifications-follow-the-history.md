# 0041. Notifications follow the history

- Status: Accepted
- Date: 2026-11-26
- Builds on 0014 (sealed secrets), 0020 (webhooks follow the history) and 0029 (the webhook of MediaHub).

## Context

EF-42 asks for notifications to Discord, Telegram, e-mail, Gotify and a generic webhook, each on the events its owner chooses. Until now sorraa had one kind of outgoing call, the signed webhook of ADR 0020, which MediaHub follows. MediaHub keeps it as it is: its address, its secret, its body and its route (`/webhooks`) do not change.

A notification differs from that webhook in three ways. It speaks the language of a service (Discord's embeds, Telegram's bot API, SMTP), and each service has its own settings, some of them secret (a bot token, the address of a Discord webhook, which is itself a credential). It is read by a person, for whom a message about something three days old is noise. And the events a person wants include two the history does not have: a file renamed and a title removed.

## Decision

### The model

- **A notification is a connection to one service** (`notifications` table): a name, the service (`provider`), its settings, its secrets, the events it is given, whether it is on, and, as for a webhook, a cursor in the history and the reason of its last failure. The services are `discord`, `telegram`, `slack`, `signal` (through signal-cli-rest-api), `ntfy`, `gotify`, `pushover`, `email` (SMTP, with `net/smtp` from the standard library) and `webhook`, a generic webhook.
- **A service says its own fields** (`core.NotificationSchema`): key, kind (text, address, number, choice, yes/no), whether it is secret, required or written on several lines, its choices, bounds and default. The schema lives with the connector (invariant 2) and is served by `GET /notification-providers`, which the interface renders a form from; `core` checks a connection against the schema of its service.
- **Settings and secrets are two JSON objects of strings** in two columns. Each secret is sealed on its own (ADR 0014). The API never returns a secret: a connection lists the keys of the secrets it holds (`secrets`), and a draft sets a secret by giving it, clears an optional one with an empty string, and keeps it by leaving it out.
- **The message is made once, in `core`**, from the event: a title, a body, fields (quality, source, reason), a tone (grab, import, upgrade, failure, health, other), the poster of the title on TMDb when the connection asks for it, in French or English as the connection says. Each connector puts that message in the shape of its service. The generic webhook sends the body MediaHub receives (`WebhookPayload`), with the method, authentication and headers it is given and, when it has a secret, the signature of ADR 0020.

### Delivery

- **Notifications follow the history as webhooks do** (ADR 0020): a job (`notifications.deliver`, 15 seconds) sends each enabled connection the events above its cursor that it wants, oldest first, and moves the cursor. A connection that fails stops on that event, keeps the reason and is tried again at the next pass; the others go on. A new connection starts after the last event.
- **A person is told of now, not of the past**: a connection to a person's service passes over an event older than six hours when its turn comes. The generic webhook, read by a machine, has no such limit (`wholeHistory` in the schema).
- **At most ten messages per connection and per pass**, so that a burst (a season imported at once) goes out at the pace services accept; a service that answers 429 is tried again at the next pass.
- **An event number is never given twice** (`events.id` becomes `AUTOINCREMENT`). SQLite otherwise gives the next row the number after the highest left: removing a media whose events were the latest gave their numbers again to the next events, which every cursor had gone past, so webhooks (MediaHub's included) and notifications never heard of them. The migration starts the sequence above every webhook cursor.
- **A test is a message, not an event**: `POST /notifications/{id}/test` sends one to a saved connection, `POST /notification-tests` to a draft, before it is saved (with `notificationId`, the draft uses the secrets that connection keeps). A refusal is an outcome (200 with `detail`). Errors never quote an address or a token.

### Two new events of the history

- **`renamed`**: the files of a media were renamed (the library renaming, or a rename after a title changed). One event per media and pass: `message` is the new path when one file was renamed, `<n> files` when several.
- **`deleted`**: a title or a season was taken out of the library. `message` says whether its files were deleted (`files deleted`) or kept (`files kept`). The history of a removed title goes with it (`ON DELETE CASCADE`), so the event of its removal is kept without a media and carries what the title was in seven columns of `events` (`removed_media_id`, `removed_kind`, `removed_title`, `removed_year`, `removed_tmdb_id`, `removed_tvdb_id`, `removed_imdb_id`); a delivery names the media from them.
- Both are events like the others: they show in the history of a media, and a webhook that takes every event, MediaHub's included, receives them. The contract changes additively.

## Consequences

- One more job every 15 seconds reads the history once per enabled connection, as the webhook job does.
- A connection that was down more than six hours loses the messages of that time; the history still has them.
- A bulk rename of the whole library sends one message per media renamed, ten per pass and connection, to those who ticked the event.
- Adding a service is a package under `internal/connector/notify` with its schema, and its wiring; `core`, the store, the API and the form do not change.
- The secrets of a connection are lost with the secret key, as every sealed secret is: they are entered again.

## Alternatives considered

- **Making each service a webhook with a template of its body**: the user writes Discord's JSON by hand, and a secret in an address (Discord, Slack) shows in the list.
- **A column per field**: every service adds columns, and the store changes with each new service.
- **Calling the services from the use cases**: loses what happens while a service is down, and forgets the paths that were not wired (ADR 0020).
- **Delivering the whole backlog to people too**: a service back after a day floods a channel with a day of messages.
- **Keeping the removed title in the message**: a delivery could not say its numbers, which a receiver needs to find it.
