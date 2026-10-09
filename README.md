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

- Requirements: `Cahier des charges – Gestionnaire unifié séries & films (fusion Sonarr Radarr).md`
- Architecture decisions: [`docs/adr/`](docs/adr/)
- API contract: [`api/openapi.yaml`](api/openapi.yaml)

## License

[PolyForm Noncommercial 1.0.0](LICENSE.md): the source is open, commercial
use is not permitted.
