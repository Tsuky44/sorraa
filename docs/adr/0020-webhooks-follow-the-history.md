# 0020. Webhooks follow the history

- Status: Accepted (its mentions of OnyxHub are superseded by 0028)
- Date: 2026-10-23

## Context

OnyxHub, and any tool that takes requests, must hear about what happens to the library without polling it (API-03, EA-06). What happens is already written down: every search that found nothing, grab, import, upgrade and failure is a line of the history (EF-41), recorded by the use case it comes from.

## Decision

- **The history is the outbox.** A webhook holds a cursor, the identifier of the last event it went through. A periodic job (15 seconds) sends each enabled webhook the events above its cursor, oldest first, and moves the cursor after each delivery. No use case calls a webhook: recording an event is enough, so no event can be forgotten by a code path that did not think of webhooks.
- **Ordered and not skipped.** A delivery that fails stops that webhook at the event it failed on, records the reason (`lastError`) and tries again at the next pass; the other webhooks go on. The cursor survives a restart.
- **A new webhook starts after the last event**: it is told what happens from now on, not the history.
- **Signed.** The body is JSON; the headers carry the event, its number, the Unix time and `sha256=` and the HMAC-SHA256 of `<time>.<body>` under the secret of the webhook. The secret is required to declare a webhook, sealed at rest (ADR 0014) and never returned. An address carries no credentials.
- **The delivery carries the requests for its media** as they stand after the event (id, requester, state per season), so a receiver such as OnyxHub need not ask for them. The body changes additively (`WebhookPayload` in the contract).
- **The receiver is declared, not discovered**: `/api/v1/webhooks` (create, list, replace, remove) and `/webhooks/{id}/test`, which sends a `test` event and reports the outcome. Errors never quote the address, which can hold a secret.
- Delivery is at least once: a receiver that answered after sorraa gave up sees the event again, and the event number makes it recognisable.

## Consequences

- Latency is the job interval, at most 15 seconds, which is fine for state changes of downloads.
- A receiver that is down for a long time gets the whole backlog in order when it returns, in batches of 50 per pass.
- The history table is read by the webhooks: a future pruning of it must keep what an enabled webhook has not been through.
- Events other than the six of the history (a request created, a request served) are not events yet; a request becoming `available` is seen in the `imported` delivery that completed it.

## Alternatives considered

- Calling the webhooks from each use case: it forgets whichever path was not wired, and loses events when the receiver is down.
- A dedicated outbox table filled by the use cases: a second record of the same fact next to the history.
- WebSocket or SSE only: the receiver must stay connected; the specification asks for signed outgoing webhooks, and the event stream (API-02) stays a separate need of the interface.
