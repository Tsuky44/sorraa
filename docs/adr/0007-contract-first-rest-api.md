# 0007. Contract-first REST API

- Status: Accepted
- Date: 2026-10-09

## Context

The web interface is one client of the API among others, every feature must exist in the API, and the API is documented with OpenAPI and versioned under `/api/v1` (section 8). MediaHub will integrate against it.

## Decision

`api/openapi.yaml` is written first and is the contract. `oapi-codegen` generates the server interface and types (strict server, standard `net/http`) into `internal/api/apigen`; `openapi-typescript` generates the web client types into `web/src/api/schema.d.ts`. Errors are `application/problem+json` (RFC 9457) with a stable `code`. Lists are paginated by cursor. Changes under `/api/v1` are additive.

## Consequences

Server, documentation and web client cannot drift apart: a contract change that the code does not follow fails to compile. Handlers are thin adapters between generated types and `internal/app`.

## Alternatives considered

- Code-first with generated documentation: the contract becomes a by-product and drifts towards what was convenient to implement.
- GraphQL or gRPC: the requirements decide on REST.
