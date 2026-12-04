package qbittorrent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// listedTorrent is what the full list of qBittorrent says of one torrent. The
// hash is the key of the list, not a field.
type listedTorrent struct {
	Name         string  `json:"name"`
	Category     string  `json:"category"`
	Tags         string  `json:"tags"`
	Size         int64   `json:"size"`
	Progress     float64 `json:"progress"`
	ContentPath  string  `json:"content_path"`
	AddedOn      int64   `json:"added_on"`
	CompletionOn int64   `json:"completion_on"`
	LastActivity int64   `json:"last_activity"`
}

// Space returns the torrents qBittorrent holds and the room left on the disk
// it saves to, in one look (the full synchronisation of its Web API, which
// is the only call that tells the room). FreeBytes is negative when the
// client does not say.
func (c *Client) Space(ctx context.Context, client core.DownloadClient) (core.ClientSpace, error) {
	session, err := c.login(ctx, client)
	if err != nil {
		return core.ClientSpace{}, fmt.Errorf("ask download client %q: %w", client.Name, err)
	}
	answer, err := c.callLimited(ctx, client, session, http.MethodGet, "sync/maindata?rid=0", "", nil, maxListBytes)
	if err != nil {
		return core.ClientSpace{}, fmt.Errorf("ask download client %q: %w", client.Name, err)
	}

	var data struct {
		Torrents    map[string]listedTorrent `json:"torrents"`
		ServerState struct {
			Free *int64 `json:"free_space_on_disk"`
		} `json:"server_state"`
	}
	if err := json.Unmarshal([]byte(answer), &data); err != nil {
		return core.ClientSpace{}, fmt.Errorf("ask download client %q: %w: not a synchronisation", client.Name, core.ErrDownloadClientInvalidResponse)
	}

	space := core.ClientSpace{FreeBytes: -1, Torrents: make([]core.ClientTorrent, 0, len(data.Torrents))}
	if data.ServerState.Free != nil {
		space.FreeBytes = *data.ServerState.Free
	}
	for hash, t := range data.Torrents {
		space.Torrents = append(space.Torrents, core.ClientTorrent{
			Hash:         strings.ToLower(hash),
			Name:         t.Name,
			Category:     t.Category,
			Tags:         splitTags(t.Tags),
			Size:         max(t.Size, 0),
			Complete:     t.Progress >= 1,
			ContentPath:  t.ContentPath,
			AddedAt:      unixTime(t.AddedOn),
			CompletedAt:  unixTime(t.CompletionOn),
			LastActivity: unixTime(t.LastActivity),
		})
	}
	slices.SortFunc(space.Torrents, func(a, b core.ClientTorrent) int { return strings.Compare(a.Hash, b.Hash) })

	return space, nil
}

// TorrentFiles returns the files of a torrent: their paths in it and their
// sizes.
func (c *Client) TorrentFiles(ctx context.Context, client core.DownloadClient, hash string) ([]core.TorrentFile, error) {
	session, err := c.login(ctx, client)
	if err != nil {
		return nil, fmt.Errorf("ask download client %q: %w", client.Name, err)
	}
	answer, err := c.callLimited(ctx, client, session, http.MethodGet, "torrents/files?"+url.Values{"hash": {hash}}.Encode(), "", nil, maxListBytes)
	if err != nil {
		return nil, fmt.Errorf("ask download client %q for the files of %s: %w", client.Name, hash, err)
	}
	var listed []struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	}
	if err := json.Unmarshal([]byte(answer), &listed); err != nil {
		return nil, fmt.Errorf("ask download client %q for the files of %s: %w: not a list of files", client.Name, hash, core.ErrDownloadClientInvalidResponse)
	}
	files := make([]core.TorrentFile, 0, len(listed))
	for _, file := range listed {
		files = append(files, core.TorrentFile{Path: file.Name, Size: max(file.Size, 0)})
	}

	return files, nil
}

// Remove deletes torrents, with the files they downloaded, in one call.
func (c *Client) Remove(ctx context.Context, client core.DownloadClient, hashes []string) error {
	if len(hashes) == 0 {
		return nil
	}

	session, err := c.login(ctx, client)
	if err != nil {
		return fmt.Errorf("remove from download client %q: %w", client.Name, err)
	}
	form := url.Values{"hashes": {strings.Join(hashes, "|")}, "deleteFiles": {"true"}}
	if _, err := c.call(ctx, client, session, http.MethodPost, "torrents/delete", "application/x-www-form-urlencoded", strings.NewReader(form.Encode())); err != nil {
		return fmt.Errorf("remove from download client %q: %w", client.Name, err)
	}

	return nil
}

// splitTags reads the tags of a torrent, which qBittorrent separates with
// commas.
func splitTags(tags string) []string {
	var out []string
	for _, tag := range strings.Split(tags, ",") {
		if tag = strings.TrimSpace(tag); tag != "" {
			out = append(out, tag)
		}
	}

	return out
}

// unixTime reads a date of qBittorrent, which is zero or negative when
// there is none.
func unixTime(seconds int64) time.Time {
	if seconds <= 0 {
		return time.Time{}
	}

	return time.Unix(seconds, 0).UTC()
}
