# 0024. Accounts for the interface

- Status: Accepted
- Date: 2026-10-23

## Context

ADR 0023 let tools reach the API with a key and left the interface with none: once keys are required, a browser that does not come from the machine itself (a container's network, another computer) is refused like any tool. People should sign in with an account, and keys should stay for tools such as MediaHub (NF-04).

## Decision

- **An account is a username and a password.** The password is kept as an Argon2id hash with its own random salt (time 3, 64 MiB, 4 lanes), in `accounts`. There is no way to read it back.
- **The first account is made from the interface** (`POST /auth/setup`), and only while there is none: the check and the insert are one transaction, so one caller wins. Making it **turns the requirement on**: from then on a call from beyond the local machine needs a session or a key.
- **Signing in** (`POST /auth/login`) opens a session of 30 days: 256 random bits in a cookie, of which only the SHA-256 is kept (`sessions`). The cookie is `HttpOnly`, `SameSite=Strict` (this is the CSRF defence: a page of another site never sends it) and `Secure` when the call came over TLS. `POST /auth/logout` deletes the session. A wrong name and a wrong password give the same answer, after the same work.
- **The guard accepts either** a valid session or a valid API key, beyond the local machine and while the requirement is on. `/auth/status`, `/auth/setup`, `/auth/login`, `/auth/logout` and the health check need neither. The requirement can be turned on with a key or an account, and revoking the last key turns it off only when no account is left.
- **`GET /auth/status`** says whether this caller has to sign in, whether an account exists and whether this caller is signed in, so the interface can show a sign-in or a first-account screen instead of failing call after call.

## Consequences

- Behind a reverse proxy on the same machine every call still looks local (ADR 0023): the proxy carries the protection.
- Until the first account exists, whoever reaches sorraa can make it, like any first-run screen; sorraa still listens on the local machine only unless `SORRAA_ALLOW_REMOTE` says otherwise.
- Not done here: more than one account, changing a password, recovering a lost one (a sign-in from the machine itself needs none, and the database can be edited there), and slowing down repeated wrong passwords (the cost of Argon2id is the only brake for now).

## Alternatives considered

- Keeping the API key in the browser: what the interface asked for before this decision. It makes a person handle a tool's secret.
- Trusting a list of networks: it cannot tell a person from a tool, and a container's network is shared with both.
