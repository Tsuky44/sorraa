# 0023. API keys

- Status: Accepted
- Date: 2026-10-23

## Context

Tools that take requests, such as MediaHub, and any other tool talk to the API. Until now nothing identified them, so sorraa listened on the local machine only (NF-04). A tool on another machine needs a way in that an administrator hands out and takes back.

## Decision

- **A key is 256 random bits** (`srr_` and base64url), made in Settings → API keys (`POST /api-keys`) and **shown once**. Only its SHA-256 and its first characters are kept: a key has nothing to guess, so a plain hash is enough, and a leaked database gives no key.
- A tool sends it as `Authorization: Bearer <key>` or `X-Api-Key`. Each key has a name and a last-used time (written at most once a minute). `DELETE /api-keys/{id}` revokes it.
- **Requiring keys is a setting** (`/api-access`), off by default so that nothing existing stops working. On, a call that does not come from the loopback address of the machine needs a valid key, except the health check. A call from the machine itself never does, so the interface stays usable there. It cannot be turned on without a key, and revoking the last key turns it off: nobody is locked out by clicking.
- The rule goes in front of the whole API (a middleware), not in each handler.

## Consequences

- Behind a reverse proxy on the same machine every call looks local: the proxy has to carry the protection itself.
- The interface served to another machine (or through a container's network, where every call looks remote) is one more caller: it asks for a key when the API refuses it and keeps it in the browser, sent as `X-Api-Key`. A login for people stays left for later.
- The listening guard (`SORRAA_ALLOW_REMOTE`) stays: keys make remote use safe, they do not turn it on.

## Alternatives considered

- Sessions and a login for the interface: a larger piece of work, for people rather than tools; left for later.
- Trusting `X-Forwarded-For`: it can be forged by whoever reaches sorraa directly.
