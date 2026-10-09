# sorraa

A single self-hosted service that automates acquiring, importing and managing
a library of TV series **and** films, where two separate tools are needed
today.

> Status: early development. Nothing here is usable yet.

sorraa manages content you already have the right to use. It ships no content
and no indexer.

## Development

Requirements: Go 1.27+, Node 24+.

```bash
go run ./tools/dev check    # format, lint, tests, API contract, web build
go run ./tools/dev hooks    # install the git hooks
go run ./cmd/sorraa         # start the server on :8787
```

`make check` and friends wrap the same commands where `make` is available.
`go run ./tools/dev build` embeds the web interface and writes `bin/sorraa`.

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `SORRAA_LISTEN` | `127.0.0.1:8787` | Listen address. Only loopback addresses are accepted until authentication exists. |
| `SORRAA_DATA_DIR` | `data` | Where the database lives. |
| `SORRAA_TMDB_TOKEN` | — | Your TMDb credential: the "API Read Access Token" or the "API Key". Required to search and add titles. |
| `SORRAA_SECRET_KEY` | — | The key that encrypts the secrets kept in the database (API keys of indexers): 32 random bytes in base64 or hexadecimal, for instance from `openssl rand -base64 32`. When unset, sorraa creates one in `secret.key` in the data directory. |

Secrets are encrypted at rest ([ADR 0014](docs/adr/0014-secrets-sealed-with-aes-gcm.md)). The database alone does not
give them away, but a copy of the whole data directory does when the key lives in it: set `SORRAA_SECRET_KEY` to keep
the key elsewhere. Without the key the stored API keys cannot be read and have to be entered again.

Metadata comes from TMDb with your own token. This product uses the TMDB API
but is not endorsed or certified by TMDB.

- Requirements: `Cahier des charges – Gestionnaire unifié séries & films (fusion Sonarr Radarr).md`
- Architecture decisions: [`docs/adr/`](docs/adr/)
- API contract: [`api/openapi.yaml`](api/openapi.yaml)

## License

[PolyForm Noncommercial 1.0.0](LICENSE.md): the source is open, commercial
use is not permitted.
