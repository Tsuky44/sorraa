# 0011. Client-side routing with React Router

- Status: Accepted
- Date: 2026-10-09

## Context

The interface grows from one screen to several reached from a side menu: the library, adding a title, the page of one media, the system page (UI-01, UI-03, UI-05). Each must have its own address, so that a page can be reloaded, bookmarked and reached with the browser's back button. The server already answers `index.html` for any path that is not a file (ADR 0009).

## Decision

Screens are routes of [React Router](https://reactrouter.com), used as a library (`BrowserRouter`, declarative `Routes`), not as a framework: no loaders, no server rendering. Data stays with the query cache. Filters that change what a screen lists live in the query string (`/?kind=series`), so that a filtered view has an address too.

## Consequences

One more runtime dependency of the interface. Routes are absolute from `/`: serving the interface under a base path (DEP-04) will need the router's `basename` set from the configured base URL.

## Alternatives considered

- A hand-written router on the History API: enough for four screens, but nested layouts, active links and parameters would be rewritten and maintained here.
- Hash routes (`/#/media/1`): no server fallback needed, but the fallback already exists and plain paths read better.
- TanStack Router: typed routes, but a heavier setup than the interface needs today.
