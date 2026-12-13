# 0071. The message of a health problem ends as restored, with how long it lasted

- Status: Accepted
- Date: 2026-12-13
- Builds on 0024 (health of the installation), 0043 (notifications) and 0053 (a message that changes).

## Context

A health problem was told by one message and the return to health by another. On Discord, an indexer that failed for a quarter of an hour left two messages: the first still said there was a problem, the second did not say which one was over nor how long it lasted.

## Decision

- **On a connection that follows (`live`), the return to health changes the messages of the problems it ends** instead of adding one. Each becomes `Santé rétablie`, in the colour of that tone, and says the problem it told and its `Durée`: from the event of that problem to the one of the return to health.
- **A new message is still sent when none could be changed**: a service that cannot change a message, a connection that does not follow, a message that was deleted. It says how long the outage lasted, from its first problem.
- **A table `notification_health`** keeps what a service knows each of these messages by, per connection and event. `notification_live` is keyed by grab and its phases are those of a grab. A row goes once its message is changed. One left by an earlier outage is dropped unchanged, its time being unknown to the message.
- A message is kept only when the connection wants `health_restored` too: without it, nothing is to be said of the return.
- At most four messages are changed per connection and pass, the limit of ADR 0053. The event of the return to health is told again at the next pass for those left.
- The body of the generic webhook and of the webhooks does not change.

## Consequences

- A change alerts nobody: on a connection that follows, the return to health is seen in the channel but makes no sound.
- The return to health is written once no problem that degrades is left (ADR 0024). A problem solved while another lasts is said restored with that other, and its time runs until then.
- Health is checked every five minutes: the time is right to that much.

## Alternatives considered

- **Changing the message and sending another**: it alerts, but leaves the two messages this removes.
- **An event per problem solved**: the time of each would be exact, but it is a new kind of event for every receiver of the history.
- **A health phase in `notification_live`**: its key is a grab, and SQLite would need the table rebuilt to change the check on its phases.
