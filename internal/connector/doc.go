// Package connector groups the integrations with external services.
//
// Each family (metadata, indexer, downloader, remotefs, mediaserver, notify) has one
// port declared by its consumer and one sub-package per service. A service is
// added without touching the core.
package connector
