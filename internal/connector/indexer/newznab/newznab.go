// Package newznab asks indexers that speak the Newznab protocol, or
// Torznab, its variant for torrents, for what they are and for releases.
//
// The API key of an indexer travels in the URL, as the protocol wants: no
// error this package returns carries a request URL, so that the key stays
// out of logs and answers.
package newznab

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

const (
	requestTimeout = 30 * time.Second
	maxBodyBytes   = 16 << 20
	// pageSize is how many releases one search asks for.
	pageSize = core.FeedPageSize
	// maxDescription bounds what is quoted of an indexer's own message.
	maxDescription = 200
	// maxTorrentBytes bounds a torrent file; maxRedirects how far a
	// download address is followed.
	maxTorrentBytes = 16 << 20
	maxRedirects    = 5
	userAgent       = "sorraa"

	// The standard categories.
	categoryMovies = "2000"
	categoryTV     = "5000"
)

// Client asks Newznab and Torznab indexers.
type Client struct {
	http *http.Client
	// direct is the same client, but one that follows no redirect: where
	// a download address leads is looked at step by step.
	direct *http.Client
}

// New returns a client; httpClient may be nil.
func New(httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: requestTimeout}
	}
	direct := *httpClient
	direct.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	return &Client{http: httpClient, direct: &direct}
}

// FetchTorrent downloads what the download address of a torrent release
// leads to: a torrent file, or the magnet link the address is or redirects
// to. The address usually holds a key: it appears in no error.
//
// It returns an error wrapping core.ErrIndexerUnreachable,
// core.ErrIndexerUnauthorized or core.ErrIndexerInvalidResponse.
func (c *Client) FetchTorrent(ctx context.Context, address string) (core.ReleaseFile, error) {
	for range maxRedirects + 1 {
		if core.IsMagnet(address) {
			return core.ReleaseFile{Magnet: address}, nil
		}
		if !strings.HasPrefix(address, "http://") && !strings.HasPrefix(address, "https://") {
			return core.ReleaseFile{}, fmt.Errorf("fetch release: %w: an address that is neither on the web nor a magnet link", core.ErrIndexerInvalidResponse)
		}

		data, next, err := c.fetchStep(ctx, address)
		if err != nil {
			return core.ReleaseFile{}, fmt.Errorf("fetch release: %w", err)
		}
		if next == "" {
			if _, err := core.TorrentInfoHash(data); err != nil {
				// A login page, an error page: anything but the file.
				return core.ReleaseFile{}, fmt.Errorf("fetch release: %w: what was downloaded is not a torrent file", core.ErrIndexerInvalidResponse)
			}

			return core.ReleaseFile{Data: data}, nil
		}
		address = next
	}

	return core.ReleaseFile{}, fmt.Errorf("fetch release: %w: more than %d redirects", core.ErrIndexerInvalidResponse, maxRedirects)
}

// fetchStep asks one address and returns either its content or where it
// redirects to.
func (c *Client) fetchStep(ctx context.Context, address string) (data []byte, next string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, "", fmt.Errorf("%w: an address that is not valid", core.ErrIndexerInvalidResponse)
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.direct.Do(req) //nolint:gosec // following the address an indexer gave is the purpose (ADR 0015)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, "", ctxErr
		}

		return nil, "", fmt.Errorf("%w: no answer from the address of the release", core.ErrIndexerUnreachable)
	}
	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		location := resp.Header.Get("Location")
		if location == "" {
			return nil, "", fmt.Errorf("%w: a redirect to nowhere", core.ErrIndexerInvalidResponse)
		}
		if core.IsMagnet(location) {
			return nil, location, nil
		}
		target, err := req.URL.Parse(location)
		if err != nil {
			return nil, "", fmt.Errorf("%w: a redirect that cannot be read", core.ErrIndexerInvalidResponse)
		}

		return nil, target.String(), nil
	case resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden:
		return nil, "", fmt.Errorf("%w (HTTP %d)", core.ErrIndexerUnauthorized, resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		return nil, "", fmt.Errorf("%w: HTTP %d for the release", core.ErrIndexerUnreachable, resp.StatusCode)
	}

	data, err = io.ReadAll(io.LimitReader(resp.Body, maxTorrentBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("%w: the download stopped midway", core.ErrIndexerUnreachable)
	}
	if len(data) > maxTorrentBytes {
		return nil, "", fmt.Errorf("%w: a file larger than %d bytes", core.ErrIndexerInvalidResponse, maxTorrentBytes)
	}

	return data, "", nil
}

// Caps asks an indexer what it is: the cheapest call that proves the
// address and the key.
//
// Like Search, it returns an error wrapping core.ErrIndexerUnreachable,
// core.ErrIndexerUnauthorized, core.ErrIndexerLimited or
// core.ErrIndexerInvalidResponse.
func (c *Client) Caps(ctx context.Context, indexer core.Indexer) (core.IndexerCaps, error) {
	var body capsResponse
	if err := c.get(ctx, indexer, url.Values{"t": {"caps"}}, "caps", &body); err != nil {
		return core.IndexerCaps{}, fmt.Errorf("caps of indexer %q: %w", indexer.Name, err)
	}

	return core.IndexerCaps{
		Server:      body.Server.Title,
		MovieSearch: body.Searching.Movie.Available == "yes",
		TVSearch:    body.Searching.TV.Available == "yes",
		MovieParams: body.Searching.Movie.params(),
		TVParams:    body.Searching.TV.params(),
	}, nil
}

// Search returns the releases an indexer has for a query, as it orders
// them.
func (c *Client) Search(ctx context.Context, indexer core.Indexer, query core.ReleaseQuery) ([]core.Release, error) {
	params := url.Values{"extended": {"1"}, "limit": {strconv.Itoa(pageSize)}}
	switch {
	case query.Recent:
		// The feed: the plain search, without a text, over films and series.
		params.Set("t", "search")
		params.Set("cat", categoryMovies+","+categoryTV)
	case query.Kind == core.MediaKindMovie:
		params.Set("t", "movie")
		params.Set("cat", categoryMovies)
	case query.Kind == core.MediaKindSeries:
		params.Set("t", "tvsearch")
		params.Set("cat", categoryTV)
		if query.Season != nil {
			params.Set("season", strconv.Itoa(*query.Season))
		}
		if query.Season != nil && query.Episode != nil {
			params.Set("ep", strconv.Itoa(*query.Episode))
		}
	default:
		return nil, fmt.Errorf("search indexer %q: %w: unknown kind %q", indexer.Name, core.ErrInvalid, query.Kind)
	}
	if query.Text != "" && !query.Recent {
		params.Set("q", query.Text)
	}
	if !query.Recent {
		setIDs(params, indexer, query)
	}

	var body rssResponse
	if err := c.get(ctx, indexer, params, "rss", &body); err != nil {
		return nil, fmt.Errorf("search indexer %q: %w", indexer.Name, err)
	}

	releases := make([]core.Release, 0, len(body.Channel.Items))
	for _, item := range body.Channel.Items {
		if release, ok := item.release(indexer); ok {
			releases = append(releases, release)
		}
	}

	return releases, nil
}

type capsResponse struct {
	Server struct {
		Title string `xml:"title,attr"`
	} `xml:"server"`
	Searching struct {
		Movie searchMode `xml:"movie-search"`
		TV    searchMode `xml:"tv-search"`
	} `xml:"searching"`
}

type searchMode struct {
	Available       string `xml:"available,attr"`
	SupportedParams string `xml:"supportedParams,attr"`
}

// params lists, in lower case, what a search accepts; nothing when the
// search is not available.
func (m searchMode) params() []string {
	if m.Available != "yes" {
		return nil
	}
	var params []string
	for _, param := range strings.Split(m.SupportedParams, ",") {
		if param = strings.ToLower(strings.TrimSpace(param)); param != "" {
			params = append(params, param)
		}
	}

	return params
}

// setIDs asks for the numbers of a title. Newznab writes the IMDb number
// without its "tt", Torznab with it.
func setIDs(params url.Values, indexer core.Indexer, query core.ReleaseQuery) {
	if digits := strings.TrimPrefix(strings.ToLower(query.IMDBID), "tt"); digits != "" {
		if indexer.Protocol == core.IndexerTorznab {
			params.Set("imdbid", "tt"+digits)
		} else {
			params.Set("imdbid", digits)
		}
	}
	if query.TMDBID > 0 {
		params.Set("tmdbid", strconv.FormatInt(query.TMDBID, 10))
	}
	if query.TVDBID > 0 {
		params.Set("tvdbid", strconv.FormatInt(query.TVDBID, 10))
	}
}

// imdbID reads an IMDb number as indexers state it, with or without its
// "tt", and writes it as IMDb does: "tt" and at least seven digits.
func imdbID(text string) string {
	digits := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(text)), "tt")
	number, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || number <= 0 {
		return ""
	}

	return fmt.Sprintf("tt%07d", number)
}

// positiveID reads a TMDb or TVDB number; anything else is none.
func positiveID(text string) int64 {
	number, err := strconv.ParseInt(text, 10, 64)
	if err != nil || number <= 0 {
		return 0
	}

	return number
}

type errorResponse struct {
	Code        int    `xml:"code,attr"`
	Description string `xml:"description,attr"`
}

type rssResponse struct {
	Channel struct {
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
}

type rssItem struct {
	Title     string `xml:"title"`
	GUID      string `xml:"guid"`
	Link      string `xml:"link"`
	Comments  string `xml:"comments"`
	PubDate   string `xml:"pubDate"`
	Size      string `xml:"size"`
	Enclosure struct {
		URL    string `xml:"url,attr"`
		Length string `xml:"length,attr"`
	} `xml:"enclosure"`
	// Attrs is the newznab:attr or torznab:attr elements: the tag has no
	// namespace, so that it matches both.
	Attrs []struct {
		Name  string `xml:"name,attr"`
		Value string `xml:"value,attr"`
	} `xml:"attr"`
}

// release maps an item of the feed; an item without a name or without
// anything to download is not a release.
func (item rssItem) release(indexer core.Indexer) (core.Release, bool) {
	attrs := make(map[string]string, len(item.Attrs))
	for _, attr := range item.Attrs {
		attrs[strings.ToLower(attr.Name)] = strings.TrimSpace(attr.Value)
	}

	release := core.Release{
		IndexerID:   indexer.ID,
		Protocol:    indexer.DownloadProtocol(),
		Name:        strings.TrimSpace(item.Title),
		GUID:        strings.TrimSpace(item.GUID),
		DownloadURL: firstOf(item.Enclosure.URL, item.Link),
		InfoURL:     httpURL(item.Comments),
		Size:        firstSize(attrs["size"], item.Enclosure.Length, item.Size),
		PublishedAt: parseDate(item.PubDate),
		IMDBID:      imdbID(firstOf(attrs["imdbid"], attrs["imdb"])),
		TMDBID:      positiveID(firstOf(attrs["tmdbid"], attrs["tmdb"])),
		TVDBID:      positiveID(firstOf(attrs["tvdbid"], attrs["tvdb"])),
	}
	if release.Protocol == core.DownloadTorrent {
		release.DownloadURL = firstOf(release.DownloadURL, attrs["magneturl"])
		release.InfoHash = strings.ToLower(attrs["infohash"])
		release.Seeders = count(attrs["seeders"])
		// Torznab counts seeders among the peers; some indexers state the
		// leechers themselves.
		if leechers, stated := attrs["leechers"]; stated {
			release.Leechers = count(leechers)
		} else {
			release.Leechers = max(count(attrs["peers"])-release.Seeders, 0)
		}
		// Torznab gives the share of the download that counts against the
		// ratio: none of it for a freeleech torrent.
		if factor, err := strconv.ParseFloat(attrs["downloadvolumefactor"], 64); err == nil && factor == 0 {
			release.Flags = []string{core.FlagFreeleech}
		}
	}
	if release.GUID == "" {
		release.GUID = release.DownloadURL
	}

	return release, release.Name != "" && release.DownloadURL != ""
}

func firstOf(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}

	return ""
}

func firstSize(values ...string) int64 {
	for _, value := range values {
		if size, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err == nil && size > 0 {
			return size
		}
	}

	return 0
}

func count(text string) int {
	n, err := strconv.Atoi(text)
	if err != nil || n < 0 {
		return 0
	}

	return n
}

// httpURL keeps a link a browser can follow, and nothing else.
func httpURL(text string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "http://") || strings.HasPrefix(text, "https://") {
		return text
	}

	return ""
}

// The ways indexers write a date; RFC 1123 is what the protocol says.
var dateLayouts = []string{
	"Mon, 2 Jan 2006 15:04:05 -0700",
	"Mon, 2 Jan 2006 15:04:05 MST",
	"2 Jan 2006 15:04:05 -0700",
	time.RFC3339,
}

// parseDate reads the date of a release. One that cannot be read is
// unknown rather than a failure of the whole search.
func parseDate(text string) time.Time {
	text = strings.TrimSpace(text)
	for _, layout := range dateLayouts {
		if date, err := time.Parse(layout, text); err == nil {
			return date.UTC()
		}
	}

	return time.Time{}
}

// endpoint returns where the API of an indexer answers.
func endpoint(indexer core.Indexer, params url.Values) string {
	address := strings.TrimRight(indexer.URL, "/")
	if !strings.HasSuffix(address, "/api") {
		address += "/api"
	}
	if indexer.APIKey != "" {
		params.Set("apikey", indexer.APIKey)
	}

	return address + "?" + params.Encode()
}

// get asks the API of an indexer and decodes the document it answers with
// into into, when its root element is the wanted one.
func (c *Client) get(ctx context.Context, indexer core.Indexer, params url.Values, root string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint(indexer, params), nil)
	if err != nil {
		// Not wrapped: the error quotes the URL, which holds the key.
		return fmt.Errorf("%w: its URL is not valid", core.ErrIndexerUnreachable)
	}
	req.Header.Set("Accept", "application/rss+xml, application/xml, text/xml")
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.http.Do(req) //nolint:gosec // asking the address its administrator gave is the purpose
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		// The transport error is dropped on purpose: it embeds the request URL.
		return fmt.Errorf("%w: no answer from its address", core.ErrIndexerUnreachable)
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("%w (HTTP %d)", core.ErrIndexerUnauthorized, resp.StatusCode)
	case http.StatusTooManyRequests:
		return &core.IndexerLimitedError{RetryAfter: retryAfter(resp.Header.Get("Retry-After"))}
	default:
		return fmt.Errorf("%w: it answered HTTP %d", core.ErrIndexerUnreachable, resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		return fmt.Errorf("%w: its answer stopped midway", core.ErrIndexerUnreachable)
	}
	if len(data) > maxBodyBytes {
		return fmt.Errorf("%w: an answer larger than %d bytes", core.ErrIndexerInvalidResponse, maxBodyBytes)
	}

	return decode(data, root, into)
}

// decode reads the document of an answer: the wanted one, or the error an
// indexer answers with under HTTP 200.
func decode(data []byte, root string, into any) error {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.CharsetReader = charsetReader
	// Indexers are generous with entities and careless with nesting.
	decoder.Strict = false

	for {
		token, err := decoder.Token()
		if err != nil {
			return fmt.Errorf("%w: not an XML document", core.ErrIndexerInvalidResponse)
		}
		start, isStart := token.(xml.StartElement)
		if !isStart {
			continue
		}

		switch start.Name.Local {
		case root:
			if err := decoder.DecodeElement(into, &start); err != nil {
				return fmt.Errorf("%w: a %s document that cannot be read", core.ErrIndexerInvalidResponse, root)
			}

			return nil
		case "error":
			var failure errorResponse
			if err := decoder.DecodeElement(&failure, &start); err != nil {
				return fmt.Errorf("%w: an error that cannot be read", core.ErrIndexerInvalidResponse)
			}

			return failure.err()
		default:
			return fmt.Errorf("%w: a %s document, not %s", core.ErrIndexerInvalidResponse, quoted(start.Name.Local), root)
		}
	}
}

// err turns the error of an indexer into one of ours, by the codes the
// protocol defines: 1xx for the account, 500 and 501 for its limits, 910
// for an API that is switched off.
func (e errorResponse) err() error {
	said := fmt.Sprintf("code %d: %s", e.Code, quoted(e.Description))
	switch {
	case e.Code >= 100 && e.Code < 200, e.Code == 910:
		return fmt.Errorf("%w (%s)", core.ErrIndexerUnauthorized, said)
	case e.Code == 500, e.Code == 501:
		return fmt.Errorf("%w (%s)", &core.IndexerLimitedError{}, said)
	default:
		return fmt.Errorf("%w: it refused the request (%s)", core.ErrIndexerInvalidResponse, said)
	}
}

// quoted bounds a text the indexer wrote before it is repeated.
func quoted(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > maxDescription {
		text = text[:maxDescription] + "…"
	}

	return strconv.Quote(text)
}

// retryAfter reads how long a limited indexer asks to be left alone: the
// header in its number-of-seconds form.
func retryAfter(header string) time.Duration {
	seconds, err := strconv.Atoi(strings.TrimSpace(header))
	if err != nil || seconds <= 0 {
		return 0
	}

	return time.Duration(seconds) * time.Second
}

// charsetReader reads the encodings indexers use besides UTF-8.
func charsetReader(charset string, input io.Reader) (io.Reader, error) {
	switch strings.ToLower(charset) {
	case "utf-8", "utf8", "us-ascii", "ascii":
		return input, nil
	case "iso-8859-1", "latin1", "latin-1", "windows-1252":
		return &latin1Reader{input: input}, nil
	default:
		return nil, fmt.Errorf("unsupported charset %q", charset)
	}
}

// latin1Reader turns ISO 8859-1 into UTF-8: each byte is the code point of
// the same number.
type latin1Reader struct {
	input   io.Reader
	pending []byte
}

func (r *latin1Reader) Read(out []byte) (int, error) {
	if len(r.pending) == 0 {
		raw := make([]byte, max(len(out)/2, 1))
		n, err := r.input.Read(raw)
		for _, b := range raw[:n] {
			r.pending = append(r.pending, string(rune(b))...)
		}
		if n == 0 {
			return 0, err
		}
	}
	n := copy(out, r.pending)
	r.pending = r.pending[n:]

	return n, nil
}
