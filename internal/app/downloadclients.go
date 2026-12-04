package app

import (
	"context"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/core"
)

// DownloadClientStore is the port to the persisted download clients.
type DownloadClientStore interface {
	// CreateDownloadClient returns core.ErrDownloadClientExists for a name
	// another client has.
	CreateDownloadClient(ctx context.Context, client core.DownloadClient) (core.DownloadClient, error)
	DownloadClient(ctx context.Context, id int64) (core.DownloadClient, error)
	// DownloadClients returns the clients, the one to use first first.
	DownloadClients(ctx context.Context) ([]core.DownloadClient, error)
	UpdateDownloadClient(ctx context.Context, client core.DownloadClient) error
	DeleteDownloadClient(ctx context.Context, id int64) error
}

// Downloader is the port to the download clients themselves. The client it
// is given carries its password in clear.
type Downloader interface {
	// Test returns the version the client says it is.
	Test(ctx context.Context, client core.DownloadClient) (string, error)
	Add(ctx context.Context, client core.DownloadClient, download core.Download) error
	// States returns what the client says of the downloads it knows among
	// ids, by id.
	States(ctx context.Context, client core.DownloadClient, ids []string) (map[string]core.DownloadState, error)
	// Space returns the torrents the client holds and the room left on its
	// disk.
	Space(ctx context.Context, client core.DownloadClient) (core.ClientSpace, error)
	// TorrentFiles returns the files of a torrent the client holds.
	TorrentFiles(ctx context.Context, client core.DownloadClient, hash string) ([]core.TorrentFile, error)
	// Remove deletes torrents from the client, with their files.
	Remove(ctx context.Context, client core.DownloadClient, hashes []string) error
}

// DownloadClientSettings is what an administrator states of a download
// client.
type DownloadClientSettings struct {
	Name     string
	Kind     core.DownloadClientKind
	URL      string
	Username string
	// Password is the password in clear; nil keeps the one the client has.
	Password       *string
	Enabled        bool
	Priority       int
	MovieCategory  string
	SeriesCategory string
	// MaxActiveDownloads nil means core.DefaultMaxActiveDownloads (ADR 0055).
	MaxActiveDownloads *int
}

// DownloadClientTest is the outcome of logging into a download client.
type DownloadClientTest struct {
	// Failure is empty when the client let sorraa in.
	Failure core.DownloadClientFailure
	// Detail explains a failure.
	Detail string
	// Version is what the client says it is.
	Version string
}

// DownloadClients is the use cases around download clients (EF-21): one
// set of clients, shared by every media (EA-01). The password a client
// carries out of here is sealed.
type DownloadClients struct {
	store      DownloadClientStore
	downloader Downloader
	secrets    SecretBox
}

// NewDownloadClients wires the download client use cases to their ports.
func NewDownloadClients(store DownloadClientStore, downloader Downloader, secrets SecretBox) *DownloadClients {
	return &DownloadClients{store: store, downloader: downloader, secrets: secrets}
}

// List returns the download clients, the one used first first.
func (d *DownloadClients) List(ctx context.Context) ([]core.DownloadClient, error) {
	clients, err := d.store.DownloadClients(ctx)
	if err != nil {
		return nil, fmt.Errorf("list download clients: %w", err)
	}

	return clients, nil
}

// Add declares a download client.
func (d *DownloadClients) Add(ctx context.Context, settings DownloadClientSettings) (core.DownloadClient, error) {
	client, err := d.build(settings, "")
	if err != nil {
		return core.DownloadClient{}, fmt.Errorf("add download client: %w", err)
	}
	created, err := d.store.CreateDownloadClient(ctx, client)
	if err != nil {
		return core.DownloadClient{}, fmt.Errorf("add download client %q: %w", client.Name, err)
	}

	return created, nil
}

// Replace changes the settings of a download client. Its password stays
// unless another one is stated.
func (d *DownloadClients) Replace(ctx context.Context, id int64, settings DownloadClientSettings) (core.DownloadClient, error) {
	current, err := d.store.DownloadClient(ctx, id)
	if err != nil {
		return core.DownloadClient{}, fmt.Errorf("replace download client %d: %w", id, err)
	}
	client, err := d.build(settings, current.Password)
	if err != nil {
		return core.DownloadClient{}, fmt.Errorf("replace download client %d: %w", id, err)
	}
	client.ID = id
	if err := d.store.UpdateDownloadClient(ctx, client); err != nil {
		return core.DownloadClient{}, fmt.Errorf("replace download client %d: %w", id, err)
	}

	return client, nil
}

// Remove forgets a download client.
func (d *DownloadClients) Remove(ctx context.Context, id int64) error {
	if err := d.store.DeleteDownloadClient(ctx, id); err != nil {
		return fmt.Errorf("remove download client %d: %w", id, err)
	}

	return nil
}

// Test logs into a download client, which proves its address and its
// credentials. A client that fails the test is an outcome, not an error.
func (d *DownloadClients) Test(ctx context.Context, id int64) (DownloadClientTest, error) {
	client, err := d.store.DownloadClient(ctx, id)
	if err != nil {
		return DownloadClientTest{}, fmt.Errorf("test download client %d: %w", id, err)
	}

	return d.login(ctx, client)
}

// TestSettings logs into a download client with settings not saved yet:
// those of the client id, or of one to declare when id is 0. Settings that
// state no password are tried with the stored one. Nothing is saved.
func (d *DownloadClients) TestSettings(ctx context.Context, id int64, settings DownloadClientSettings) (DownloadClientTest, error) {
	var stored core.DownloadClient
	if id != 0 {
		var err error
		if stored, err = d.store.DownloadClient(ctx, id); err != nil {
			return DownloadClientTest{}, fmt.Errorf("test settings of download client %d: %w", id, err)
		}
	}
	client, err := d.build(settings, stored.Password)
	if err != nil {
		return DownloadClientTest{}, fmt.Errorf("test download client settings: %w", err)
	}
	client.ID = id

	return d.login(ctx, client)
}

// login proves the address and the credentials of a client.
func (d *DownloadClients) login(ctx context.Context, client core.DownloadClient) (DownloadClientTest, error) {
	var version string
	opened, err := d.opened(client)
	if err == nil {
		version, err = d.downloader.Test(ctx, opened)
	}
	if err != nil {
		failure := core.DownloadClientFailureOf(err)
		if failure == "" {
			return DownloadClientTest{}, fmt.Errorf("test download client %q: %w", client.Name, err)
		}

		return DownloadClientTest{Failure: failure, Detail: err.Error()}, nil
	}

	return DownloadClientTest{Version: version}, nil
}

// For returns the client a release of a protocol is handed to: the enabled
// one used first. It returns core.ErrNoDownloadClient when there is none.
func (d *DownloadClients) For(ctx context.Context, protocol core.DownloadProtocol) (core.DownloadClient, error) {
	clients, err := d.store.DownloadClients(ctx)
	if err != nil {
		return core.DownloadClient{}, fmt.Errorf("pick a download client: %w", err)
	}
	for _, client := range clients {
		if client.Enabled && client.Protocol() == protocol {
			return client, nil
		}
	}

	return core.DownloadClient{}, fmt.Errorf("%w: %s", core.ErrNoDownloadClient, protocol)
}

// Send hands a download to a client.
func (d *DownloadClients) Send(ctx context.Context, client core.DownloadClient, download core.Download) error {
	opened, err := d.opened(client)
	if err != nil {
		return err
	}

	return d.downloader.Add(ctx, opened, download)
}

// Client returns one download client, or core.ErrDownloadClientNotFound.
func (d *DownloadClients) Client(ctx context.Context, id int64) (core.DownloadClient, error) {
	client, err := d.store.DownloadClient(ctx, id)
	if err != nil {
		return core.DownloadClient{}, fmt.Errorf("download client %d: %w", id, err)
	}

	return client, nil
}

// States returns what a client says of the downloads it knows among ids.
func (d *DownloadClients) States(ctx context.Context, client core.DownloadClient, ids []string) (map[string]core.DownloadState, error) {
	opened, err := d.opened(client)
	if err != nil {
		return nil, err
	}

	return d.downloader.States(ctx, opened, ids)
}

// Space returns the torrents a client holds and the room left on its disk.
func (d *DownloadClients) Space(ctx context.Context, client core.DownloadClient) (core.ClientSpace, error) {
	opened, err := d.opened(client)
	if err != nil {
		return core.ClientSpace{}, err
	}

	return d.downloader.Space(ctx, opened)
}

// TorrentFiles returns the files of a torrent a client holds: a cleanup
// rule tells a cross-seed by them (ADR 0065).
func (d *DownloadClients) TorrentFiles(ctx context.Context, client core.DownloadClient, hash string) ([]core.TorrentFile, error) {
	opened, err := d.opened(client)
	if err != nil {
		return nil, err
	}

	return d.downloader.TorrentFiles(ctx, opened, hash)
}

// RemoveTorrents deletes torrents from a client, with their files: it is
// what a cleanup rule does (ADR 0030).
func (d *DownloadClients) RemoveTorrents(ctx context.Context, client core.DownloadClient, hashes []string) error {
	opened, err := d.opened(client)
	if err != nil {
		return err
	}

	return d.downloader.Remove(ctx, opened, hashes)
}

// build validates settings and seals the password they state; without one
// the client keeps sealedPassword.
func (d *DownloadClients) build(settings DownloadClientSettings, sealedPassword string) (core.DownloadClient, error) {
	draft := core.DownloadClientDraft{
		Name:               settings.Name,
		Kind:               settings.Kind,
		URL:                settings.URL,
		Username:           settings.Username,
		Enabled:            settings.Enabled,
		Priority:           settings.Priority,
		MovieCategory:      settings.MovieCategory,
		SeriesCategory:     settings.SeriesCategory,
		MaxActiveDownloads: settings.MaxActiveDownloads,
	}
	if settings.Password != nil {
		draft.Password = *settings.Password
	}
	client, err := core.NewDownloadClient(draft)
	if err != nil {
		return core.DownloadClient{}, err
	}

	switch {
	case settings.Password == nil:
		client.Password = sealedPassword
	case client.Password != "":
		sealed, err := d.secrets.Seal(client.Password)
		if err != nil {
			return core.DownloadClient{}, fmt.Errorf("seal the password: %w", err)
		}
		client.Password = sealed
	}

	return client, nil
}

// opened returns the client with its password in clear, for the connector
// and nothing else.
func (d *DownloadClients) opened(client core.DownloadClient) (core.DownloadClient, error) {
	if client.Password == "" {
		return client, nil
	}
	plain, err := d.secrets.Open(client.Password)
	if err != nil {
		// The cause is dropped: it must never quote what it failed to open.
		return core.DownloadClient{}, core.ErrDownloadClientPasswordUnreadable
	}
	client.Password = plain

	return client, nil
}
