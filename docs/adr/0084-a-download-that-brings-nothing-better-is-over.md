# 0084. A download that brings nothing better is over, not failed

- Status: Accepted
- Date: 2026-12-23
- Amends 0054 (the queue holds the failed imports) and 0057 (an import does not replace a file by a lesser one).

## Context

On 2026-12-23 the queue of the user's server showed 25 failed imports. Fifteen of them said `not_an_upgrade`: the library held as good or better than what was downloaded. Nothing went wrong and there was nothing to do, yet they read as failures, stayed in the queue for ever, and, as any import that may be tried again, kept their season busy: it was no longer searched.

## Decision

- **Such a grab is `unneeded`**, a status of its own, instead of `import_failed`. It is over: it leaves the queue for the ended grabs, where it has its own segment, and holds no unit.
- **Its import can still be asked for again**, one grab at a time through the API: it is a completed download again.
- **It counts as tried** (ADR 0082), as before: the release is not taken again.
- **It is not told as a failure**: the message that follows the grab ends as `Rien de mieux dans ce téléchargement`, in the colour of the imports, and so does the message sent to the services that follow nothing. The kind of the event stays `import_failed`, with its reason, for the webhooks that read it.
- **A cleanup rule may remove its torrent**: it is no longer one the library waits for.
- **A migration turns those already there** into `unneeded`.

## Consequences

- What is left under "Import failed" needs someone.
- A client of the API meets a status it does not know. The contract says it, and MediaHub shows nothing for a status it does not know.

## Alternatives considered

- **Keeping `import_failed` and hiding those with `not_an_upgrade`**: every listing, count and check of the status would have to know the reason as well.
- **Marking them `imported`**: nothing was brought in, and the counts and the history would lie.
