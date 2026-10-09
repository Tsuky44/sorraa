# 0012. Posters cached on disk and served by the API

- Status: Accepted
- Date: 2026-10-09

## Context

A title is searched and added with its poster (EF-02), and the library can be shown as a grid (UI-03). The metadata source gives the path of a poster, not the image. The interface talks to `/api/v1` only (ADR 0007), the service must stay usable when a metadata service is down (section 7: local cache) and light on a small server (NF-02).

## Decision

The API serves posters itself: `GET /posters/{file}`, where `file` is the `posterPath` of a media or of a search result without its leading slash. On the first request the image is fetched from the metadata source in one fixed display size, written to `<data dir>/cache/posters`, and served from there afterwards with a long-lived `Cache-Control`, since a poster file name never changes content.

The cache is plain files, written atomically by `internal/fileops` (`fileops.Cache`), the package that owns every file mutation. Unlike library files, cache writes are not journaled: anything in the cache can be fetched again, and the directory may be deleted at any time.

## Consequences

The browser never contacts the metadata source, and posters already seen survive an outage. The cache is not part of a backup (NF-06). It grows with searches and is never pruned yet: a clean-up rule belongs with disk-space control (EA-05). `file` is the name the metadata source gives; a second source of posters (TheTVDB) will need its names kept apart. The terms of the source on caching images are to be checked with the other terms (section 14).

## Alternatives considered

- The browser loads images from the metadata source: nothing to store, but every page view depends on a third party and tells it what the user browses.
- Images as BLOBs in SQLite: transactional without any file handling, but several hundred megabytes of rebuildable data would weigh on the database and on every backup.
- One poster endpoint per media (`/media/{id}/poster`): no poster for search results, which EF-02 asks for.
