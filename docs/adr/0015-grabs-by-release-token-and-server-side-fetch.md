# 0015 — Grabs by release token, fetched by the server

- Status: accepted
- Date: 2026-10-09

## Context

A manual search (EF-13) shows releases; taking one (EF-21) means handing it to a download client. Two facts shape how:

- The address a release is downloaded from usually holds the key of the indexer (`apikey=`, `passkey=`). NF-05 and invariant 11 keep secrets out of API answers, so a client of the API cannot send that address back.
- Following a download (EF-23), blacklisting it (EF-15) and importing it (EF-30) all need to recognise it in the download client. For a torrent that is its info hash, which the address alone does not give.

## Decision

- **A found release has a token.** A search keeps what it found in memory for 30 minutes, each release under a random token returned as its `id`. `POST /grabs` takes that token. An unknown or expired token is answered with `release_expired`: the search is made again. The cache is bounded and lost at restart; it holds nothing that cannot be asked again.
- **The server fetches the release itself**, through the connector of the indexer, then hands the content to the download client: the torrent file, or the magnet link the address redirects to. The download client never needs to reach the indexer, and never sees its key in a URL it would log.
- **The info hash is computed here** (SHA-1 of the bencoded `info` dictionary, or the `btih` of a magnet link) and stored with the grab as its `download_id`.
- **A grab is a row** of the `grabs` table: what was taken, for which media, unit and version, from which indexer, sent to which client, under which download id. The queue, the blacklist and the history build on it.
- The download client is the enabled one of the release's protocol with the lowest priority number.

## Consequences

- No secret of an indexer leaves the server, and the grab is traceable from the first second.
- A restart between a search and a grab loses the tokens: the user searches again. Automatic grabs (EF-10) will go through the same use case without tokens.
- The server downloads files an indexer points to: only `http`, `https` and `magnet` addresses are followed, bodies are bounded, and what is not a torrent is refused before it reaches the client.
- Torrents whose only hash is BitTorrent v2 are refused for now.
- Memory holds at most a few thousand found releases.

## Alternatives considered

- **Return the download address and let the client send it back**: simplest, and leaks indexer keys to every API client, browser history and proxy log.
- **Persist found releases in the database**: survives restarts, at the cost of writes on every search and a cleanup job, for data that is stale within minutes.
- **Give the address to the download client and let it fetch**: no hash until the client reports one, the client must reach the indexer, and its logs hold the key.
- **Search again at grab time from indexer id and GUID**: costs a call against the indexer's limits and may not find the release again.
