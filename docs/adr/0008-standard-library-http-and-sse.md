# 0008. Standard-library HTTP server, SSE for real time

- Status: Accepted
- Date: 2026-10-09

## Context

The service needs routing, middleware and a real-time feed for the queue and activity (section 8), behind reverse proxies and under a configurable base URL (section 11).

## Decision

Routing uses the `ServeMux` of `net/http` with method and wildcard patterns. Real-time updates are Server-Sent Events on one endpoint: the feed is server to client only.

## Consequences

No router dependency. SSE passes through reverse proxies as plain HTTP and reconnects by itself with `Last-Event-ID`. A client that must send data uses the REST API.

## Alternatives considered

- chi, echo, gin: nothing needed here that the standard mux lacks since Go 1.22.
- WebSocket: bidirectional, which is not needed, and requires proxy configuration.
