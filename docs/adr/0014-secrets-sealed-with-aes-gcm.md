# 0014 — Secrets sealed with AES-256-GCM under a configurable key

- Status: accepted
- Date: 2026-10-09

## Context

NF-05 asks for secrets (API keys of indexers, passwords of download clients) encrypted at rest, with a configurable encryption key. The first secret to store is the API key of an indexer (EF-20); those of download clients, media servers and notifications will follow.

The database is one SQLite file that users copy, back up and attach to bug reports. A secret must not be readable from that file alone.

## Decision

- A secret is stored **sealed**: AES-256-GCM, a random 96-bit nonce per value, written as `v1.` followed by the base64url of nonce and ciphertext. The prefix names the scheme, so that a later one can coexist with it.
- The key is 32 random bytes. It comes from `SORRAA_SECRET_KEY` (base64 or hexadecimal) when set. Otherwise it is read from `secret.key` in the data directory, which is created with a fresh random key at the first start.
- `internal/secret` holds the scheme and the loading of the key, on the standard library only. Use cases seal and open through a port they declare; the store keeps the sealed text and never sees the key.
- A secret is opened only at the moment it is used to call its service. It is never returned by the API (a boolean tells whether one is set), never logged, and no error message carries it or a URL that holds it.
- A value that cannot be opened (key changed or lost) is not an internal error: the service it belongs to reports that its secret has to be entered again.

## Consequences

- The database file alone, or a backup of it, gives no secret away.
- With the default key file, a copy of the whole data directory still does: protection against that needs `SORRAA_SECRET_KEY` held elsewhere (environment of the service, a container secret). The documentation has to say so.
- Losing the key loses the secrets, not the library: they are entered again.
- Changing the key is not a supported operation yet; a rotation command would open with the old key and seal with the new one.
- On Windows the mode of `secret.key` does not restrict who reads it: the directory's own access rights do.

## Alternatives considered

- **A key derived from a passphrase** (PBKDF2 or Argon2): friendlier to type, but a service has nobody to type it at start, and a weak passphrase weakens everything. A random key in a variable is what deployments already handle.
- **Encrypting the whole database** (SQLCipher or a VFS): protects everything, but needs cgo or a fork of the driver, against ADR 0004.
- **The operating system's keystore** (DPAPI, Keychain, libsecret): no common ground across Linux, Docker and Windows (DEP), and absent in containers.
- **Storing secrets in clear and relying on file permissions**: against NF-05.
