// Package qbittorrent hands releases to qBittorrent through its Web API
// (version 2).
//
// No error this package returns carries the password of the client.
package qbittorrent

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

const (
	requestTimeout = 30 * time.Second
	maxBodyBytes   = 1 << 20
	// maxListBytes bounds the answer that lists every torrent of the client.
	maxListBytes = 64 << 20
	// sessionCookie is the cookie qBittorrent names a session by.
	sessionCookie = "SID"
	// settleTime is how long a torrent handed over may take to be listed;
	// settleEvery is the pause between two looks, long enough that a client
	// slow to list it is not asked a dozen times (ADR 0050).
	settleTime  = 8 * time.Second
	settleEvery = time.Second
)

// Client speaks to qBittorrent instances. It keeps no session: each
// operation logs in, so that a client restarted meanwhile is no concern.
type Client struct {
	http   *http.Client
	settle time.Duration
}

// New returns a client; httpClient may be nil.
func New(httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: requestTimeout}
	}

	return &Client{http: httpClient, settle: settleTime}
}

// WithSettleTime sets how long Add waits for qBittorrent to list a torrent
// it was handed.
func (c *Client) WithSettleTime(wait time.Duration) *Client {
	c.settle = wait

	return c
}

// Test logs in and returns the version qBittorrent says it is.
//
// Like Add, it returns an error wrapping core.ErrDownloadClientUnreachable,
// core.ErrDownloadClientUnauthorized or
// core.ErrDownloadClientInvalidResponse.
func (c *Client) Test(ctx context.Context, client core.DownloadClient) (string, error) {
	session, err := c.login(ctx, client)
	if err != nil {
		return "", fmt.Errorf("test download client %q: %w", client.Name, err)
	}
	version, err := c.call(ctx, client, session, http.MethodGet, "app/version", "", nil)
	if err != nil {
		return "", fmt.Errorf("test download client %q: %w", client.Name, err)
	}
	// "v4.6.5", "v5.0.0": anything else is another program answering.
	if !strings.HasPrefix(version, "v") || len(version) > 40 || strings.ContainsAny(version, "<> \n") {
		return "", fmt.Errorf("test download client %q: %w: not the version of a qBittorrent", client.Name, core.ErrDownloadClientInvalidResponse)
	}

	return version, nil
}

// Add hands a release to qBittorrent, filed under the category of the
// download. It also returns core.ErrDownloadClientRejected when
// qBittorrent refuses the torrent. A torrent it already has is not a
// refusal: Add succeeds, and the download is followed as any other.
func (c *Client) Add(ctx context.Context, client core.DownloadClient, download core.Download) error {
	session, err := c.login(ctx, client)
	if err != nil {
		return fmt.Errorf("add to download client %q: %w", client.Name, err)
	}

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	fields := map[string]string{"category": download.Category}
	if download.File.Magnet != "" {
		fields["urls"] = download.File.Magnet
	}
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			return fmt.Errorf("add to download client %q: build request: %w", client.Name, err)
		}
	}
	if download.File.Magnet == "" {
		part, err := writer.CreateFormFile("torrents", "release.torrent")
		if err == nil {
			_, err = part.Write(download.File.Data)
		}
		if err != nil {
			return fmt.Errorf("add to download client %q: build request: %w", client.Name, err)
		}
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("add to download client %q: build request: %w", client.Name, err)
	}

	hash, hashErr := download.File.InfoHash()
	answer, err := c.call(ctx, client, session, http.MethodPost, "torrents/add", writer.FormDataContentType(), &form)
	if err == nil && refused(answer) {
		err = core.ErrDownloadClientRejected
	}
	if errors.Is(err, core.ErrDownloadClientRejected) && hashErr == nil {
		// A torrent the client already has is refused as a duplicate: that
		// is not a failure, the release is there to be followed.
		if present, lookErr := c.lists(ctx, client, session, hash); lookErr == nil && present {
			return nil
		}
	}
	if err != nil {
		return fmt.Errorf("add to download client %q: %w", client.Name, err)
	}

	// An answer proves nothing: some versions answer a torrent they dropped
	// as they answer one they took. Only the list of torrents tells.
	if hashErr == nil {
		present, err := c.settled(ctx, client, session, hash, c.settle)
		if err != nil {
			return fmt.Errorf("add to download client %q: %w", client.Name, err)
		}
		if !present {
			return fmt.Errorf("add to download client %q: %w: it answered but does not list the torrent", client.Name, core.ErrDownloadClientRejected)
		}
	}

	return nil
}

// settled waits for qBittorrent to list a torrent it was just handed, as it
// may take a magnet link a moment to appear. It reports true when the
// torrent is listed, or when the list cannot be read: only a readable list
// without the torrent is a refusal.
func (c *Client) settled(ctx context.Context, client core.DownloadClient, session, hash string, wait time.Duration) (bool, error) {
	query := url.Values{"hashes": {hash}}
	deadline := time.Now().Add(wait)
	for {
		answer, err := c.call(ctx, client, session, http.MethodGet, "torrents/info?"+query.Encode(), "", nil)
		if err != nil {
			return false, err
		}
		if listsOrUnreadable(answer) {
			return true, nil
		}
		if !time.Now().Before(deadline) {
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(settleEvery):
		}
	}
}

// refused tells whether the answer to an add is a refusal. Version 4 says
// "Ok." or "Fails."; version 5.1 counts the torrents it took, took later
// ("pending") or failed to take, and 5.0 may say nothing.
func refused(answer string) bool {
	if answer == "Fails." {
		return true
	}
	var counts struct {
		Success int `json:"success_count"`
		Failure int `json:"failure_count"`
		Pending int `json:"pending_count"`
	}
	if json.Unmarshal([]byte(answer), &counts) != nil {
		return false
	}

	return counts.Failure > 0 && counts.Success == 0 && counts.Pending == 0
}

// lists tells whether qBittorrent has a torrent: only a readable list that
// has it says so.
func (c *Client) lists(ctx context.Context, client core.DownloadClient, session, hash string) (bool, error) {
	query := url.Values{"hashes": {hash}}
	answer, err := c.call(ctx, client, session, http.MethodGet, "torrents/info?"+query.Encode(), "", nil)
	if err != nil {
		return false, err
	}
	var torrents []torrent
	if err := json.Unmarshal([]byte(answer), &torrents); err != nil {
		return false, nil //nolint:nilerr // a list that cannot be read does not say the torrent is there
	}

	return len(torrents) > 0, nil
}

// listsOrUnreadable tells whether an answer of torrents/info has a torrent
// in it, or is not a list that could say it has none.
func listsOrUnreadable(answer string) bool {
	var torrents []torrent
	if err := json.Unmarshal([]byte(answer), &torrents); err != nil {
		return true
	}

	return len(torrents) > 0
}

// torrent is what qBittorrent says of one torrent.
type torrent struct {
	Hash     string  `json:"hash"`
	State    string  `json:"state"`
	Progress float64 `json:"progress"`
	Left     int64   `json:"amount_left"`
	Speed    int64   `json:"dlspeed"`
	ETA      int64   `json:"eta"`
	// Ratio is the share ratio; SeedingTime how long it has seeded, in
	// seconds.
	Ratio       float64 `json:"ratio"`
	SeedingTime int64   `json:"seeding_time"`
	// ContentPath is the file of a single-file torrent, the folder of the
	// others; SavePath is the folder they are in.
	ContentPath string `json:"content_path"`
	SavePath    string `json:"save_path"`
	// Seeds are the sources connected to, Complete those in the swarm,
	// Leechs the other downloaders connected to; Availability how much of
	// the torrent the peers connected hold between them, negative when
	// qBittorrent cannot say; LastActivity when a piece last moved, in or
	// out, in Unix seconds. Absent from an older qBittorrent.
	Seeds        *int     `json:"num_seeds"`
	Complete     *int     `json:"num_complete"`
	Leechs       *int     `json:"num_leechs"`
	Availability *float64 `json:"availability"`
	LastActivity int64    `json:"last_activity"`
}

// swarm is what qBittorrent says of the sources of a torrent; not known
// when it says nothing of them.
func (t torrent) swarm() core.Swarm {
	if t.Seeds == nil && t.Complete == nil && t.Leechs == nil && t.Availability == nil {
		return core.Swarm{}
	}
	count := func(value *int) int {
		if value == nil || *value < 0 {
			return -1
		}

		return *value
	}
	availability := -1.0
	if t.Availability != nil && *t.Availability >= 0 {
		availability = *t.Availability
	}

	return core.Swarm{Known: true, Seeds: count(t.Seeds), SwarmSeeds: count(t.Complete), Peers: count(t.Leechs), Availability: availability}
}

// detailOf names what qBittorrent is doing with a torrent that its status
// does not tell, from the states it documents.
func detailOf(state string) core.ClientDetail {
	switch state {
	case "metaDL", "forcedMetaDL":
		return core.ClientMetadata
	case "checkingDL", "checkingResumeData":
		return core.ClientChecking
	case "allocating":
		return core.ClientAllocating
	case "moving":
		return core.ClientMoving
	case "error":
		return core.ClientError
	default:
		return ""
	}
}

// unknownETA is what qBittorrent answers when it cannot estimate.
const unknownETA = 8640000

// States returns what qBittorrent says of the torrents it has among the
// info hashes given, by info hash.
func (c *Client) States(ctx context.Context, client core.DownloadClient, ids []string) (map[string]core.DownloadState, error) {
	states := make(map[string]core.DownloadState, len(ids))
	if len(ids) == 0 {
		return states, nil
	}

	session, err := c.login(ctx, client)
	if err != nil {
		return nil, fmt.Errorf("ask download client %q: %w", client.Name, err)
	}
	query := url.Values{"hashes": {strings.Join(ids, "|")}}
	answer, err := c.call(ctx, client, session, http.MethodGet, "torrents/info?"+query.Encode(), "", nil)
	if err != nil {
		return nil, fmt.Errorf("ask download client %q: %w", client.Name, err)
	}
	var torrents []torrent
	if err := json.Unmarshal([]byte(answer), &torrents); err != nil {
		return nil, fmt.Errorf("ask download client %q: %w: not a list of torrents", client.Name, core.ErrDownloadClientInvalidResponse)
	}

	for _, t := range torrents {
		state := core.DownloadState{
			ID:       strings.ToLower(t.Hash),
			Status:   statusOf(t),
			Progress: t.Progress,
			Left:     t.Left,
			Speed:    t.Speed,
			Path:     cmp.Or(t.ContentPath, t.SavePath),
			Ratio:    max(t.Ratio, 0),
			SeedTime: time.Duration(max(t.SeedingTime, 0)) * time.Second,

			Detail:       detailOf(t.State),
			Swarm:        t.swarm(),
			LastActivity: unixTime(t.LastActivity),
		}
		if t.ETA > 0 && t.ETA < unknownETA {
			state.ETA = time.Duration(t.ETA) * time.Second
		}
		if state.Status == core.GrabFailed {
			state.Message = "qBittorrent reports the state " + strconv.Quote(t.State)
		}
		states[state.ID] = state
	}

	return states, nil
}

// statusOf names where a torrent stands, from the states qBittorrent
// documents. Version 5 renamed "paused" to "stopped".
//
// "error" is a torrent qBittorrent stopped because it could not write it: its
// disk is full, or the folder refuses it. The release is not at fault and the
// torrent goes on once resumed: it is paused, with the detail that says why
// (ADR 0058).
func statusOf(t torrent) core.GrabStatus {
	switch t.State {
	case "missingFiles":
		return core.GrabFailed
	case "error":
		return core.GrabPaused
	case "uploading", "stalledUP", "queuedUP", "forcedUP", "checkingUP", "pausedUP", "stoppedUP":
		return core.GrabCompleted
	case "pausedDL", "stoppedDL":
		return core.GrabPaused
	case "queuedDL", "allocating", "checkingDL", "checkingResumeData", "moving":
		return core.GrabQueued
	case "stalledDL":
		return core.GrabStalled
	case "downloading", "forcedDL", "metaDL", "forcedMetaDL":
		return core.GrabDownloading
	}
	// A state this code does not know: the progress tells the essential.
	if t.Progress >= 1 {
		return core.GrabCompleted
	}

	return core.GrabDownloading
}

// login opens a session and returns its cookie, as the Cookie header to
// send; empty for a client without user name and password, which lets its
// callers in without a session.
func (c *Client) login(ctx context.Context, client core.DownloadClient) (string, error) {
	if client.Username == "" && client.Password == "" {
		return "", nil
	}

	form := url.Values{"username": {client.Username}, "password": {client.Password}}
	req, err := c.request(ctx, client, http.MethodPost, "auth/login", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.http.Do(req) //nolint:gosec // calling the address its administrator gave is the purpose
	if err != nil {
		return "", transportError(ctx)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))

	switch {
	case resp.StatusCode == http.StatusForbidden:
		// What qBittorrent answers once too many logins failed.
		return "", fmt.Errorf("%w: it bans this address after too many failed logins", core.ErrDownloadClientUnauthorized)
	case resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent:
		return "", fmt.Errorf("%w: it answered HTTP %d to the login", core.ErrDownloadClientUnreachable, resp.StatusCode)
	case strings.HasPrefix(string(body), "Fails"):
		return "", fmt.Errorf("%w: it answered that the user name or the password is wrong", core.ErrDownloadClientUnauthorized)
	}
	// Version 5 names the cookie after the port ("QBT_SID_8080") and answers
	// 204 without a body: the session is the cookie with SID in its name.
	for _, cookie := range resp.Cookies() {
		if strings.Contains(cookie.Name, sessionCookie) {
			return cookie.Name + "=" + cookie.Value, nil
		}
	}
	if cookies := resp.Cookies(); len(cookies) > 0 && strings.HasPrefix(string(body), "Ok") {
		return cookies[0].Name + "=" + cookies[0].Value, nil
	}
	// An empty success: the caller is already trusted, and the next call
	// tells if it is not.
	if resp.StatusCode == http.StatusNoContent {
		return "", nil
	}

	return "", fmt.Errorf("%w: a login without session", core.ErrDownloadClientInvalidResponse)
}

// call runs one operation of the API and returns its answer as text.
func (c *Client) call(
	ctx context.Context, client core.DownloadClient, session, method, operation, contentType string, body io.Reader,
) (string, error) {
	return c.callLimited(ctx, client, session, method, operation, contentType, body, maxBodyBytes)
}

// callLimited is call for an answer that may be longer than maxBodyBytes.
func (c *Client) callLimited(
	ctx context.Context, client core.DownloadClient, session, method, operation, contentType string, body io.Reader, limit int64,
) (string, error) {
	req, err := c.request(ctx, client, method, operation, body)
	if err != nil {
		return "", err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if session != "" {
		req.Header.Set("Cookie", session)
	}

	resp, err := c.http.Do(req) //nolint:gosec // as in login
	if err != nil {
		return "", transportError(ctx)
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		if client.Username != "" {
			// The login went through: a refusal now is the session not being
			// accepted (a cookie a proxy dropped), not the credentials.
			return "", fmt.Errorf("%w: it answered HTTP %d after accepting the login, so the session was not kept",
				core.ErrDownloadClientUnauthorized, resp.StatusCode)
		}

		return "", core.ErrDownloadClientUnauthorized
	case http.StatusUnsupportedMediaType:
		// What qBittorrent answers to a torrent file it cannot read.
		return "", core.ErrDownloadClientRejected
	case http.StatusConflict:
		// Version 5 answers so when it took none of the torrents of an add:
		// the client is there, it is the torrent it refuses.
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))

		return "", fmt.Errorf("%w: it answered HTTP 409 %q", core.ErrDownloadClientRejected, strings.TrimSpace(string(body)))
	case http.StatusNotFound:
		return "", fmt.Errorf("%w: no qBittorrent Web API at this address", core.ErrDownloadClientInvalidResponse)
	default:
		return "", fmt.Errorf("%w: it answered HTTP %d", core.ErrDownloadClientUnreachable, resp.StatusCode)
	}

	answer, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return "", fmt.Errorf("%w: its answer stopped midway", core.ErrDownloadClientUnreachable)
	}

	return strings.TrimSpace(string(answer)), nil
}

func (c *Client) request(ctx context.Context, client core.DownloadClient, method, operation string, body io.Reader) (*http.Request, error) {
	endpoint := strings.TrimRight(client.URL, "/") + "/api/v2/" + operation
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, fmt.Errorf("%w: its URL is not valid", core.ErrDownloadClientUnreachable)
	}
	// qBittorrent refuses, as a forged request, one that does not come
	// from its own address.
	req.Header.Set("Referer", client.URL)
	req.Header.Set("Origin", client.URL)

	return req, nil
}

// transportError reports a request that got no answer. The cause is
// dropped on purpose: it says nothing an administrator could act on beyond
// "unreachable".
func transportError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	return fmt.Errorf("%w: no answer from its address", core.ErrDownloadClientUnreachable)
}
