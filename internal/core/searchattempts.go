package core

import (
	"slices"
	"strconv"
	"strings"
)

// maxTextAttempts bounds the texts one indexer is asked for in one search:
// the title, then the other titles, each a call against its limits.
const maxTextAttempts = 3

// Attempts returns the queries to ask an indexer, given what it accepts,
// to look for what q looks for, in order; the first that brings releases is
// the answer (ADR 0033). First the numbers of the title the indexer accepts
// for the kind of search, then the title and the other titles as text, each
// once however it is spelled. The feed is asked as it is.
func (q ReleaseQuery) Attempts(caps IndexerCaps) []ReleaseQuery {
	if q.Recent {
		return []ReleaseQuery{{Recent: true}}
	}
	base := ReleaseQuery{Kind: q.Kind, Season: q.Season, Episode: q.Episode}

	var attempts []ReleaseQuery
	accepted := caps.MovieParams
	if q.Kind == MediaKindSeries {
		accepted = caps.TVParams
	}
	byID := base
	if q.IMDBID != "" && slices.Contains(accepted, "imdbid") {
		byID.IMDBID = q.IMDBID
	}
	if q.TMDBID != 0 && slices.Contains(accepted, "tmdbid") {
		byID.TMDBID = q.TMDBID
	}
	if q.TVDBID != 0 && slices.Contains(accepted, "tvdbid") {
		byID.TVDBID = q.TVDBID
	}
	if byID.IMDBID != "" || byID.TMDBID != 0 || byID.TVDBID != 0 {
		attempts = append(attempts, byID)
	}

	var asked []string
	for _, text := range append([]string{q.Text}, q.OtherTexts...) {
		key := titleKey(text)
		if strings.TrimSpace(text) == "" || slices.Contains(asked, key) || len(asked) == maxTextAttempts {
			continue
		}
		asked = append(asked, key)
		byText := base
		byText.Text = text
		attempts = append(attempts, byText)
	}

	return attempts
}

// SearchQuery returns what to ask the indexers for a media, or the season
// or episode of it season and episode name: its numbers, its title and, for
// the attempts that follow, its other titles, as many as are tried. A film
// is asked with its year: without it, the remakes and the sequels come
// first.
func (m Media) SearchQuery(season, episode *int) ReleaseQuery {
	text := func(title string) string {
		if m.Kind == MediaKindMovie && m.Year != 0 {
			return SearchText(title) + " " + strconv.Itoa(m.Year)
		}

		return SearchText(title)
	}
	query := ReleaseQuery{
		Kind: m.Kind, Text: text(m.Title), Season: season, Episode: episode,
		IMDBID: m.IMDBID, TMDBID: m.TMDBID, TVDBID: m.TVDBID,
	}
	seen := []string{titleKey(m.Title)}
	for _, title := range m.Titles()[1:] {
		key := titleKey(title)
		if key == "" || slices.Contains(seen, key) || len(query.OtherTexts) == maxTextAttempts-1 {
			continue
		}
		seen = append(seen, key)
		query.OtherTexts = append(query.OtherTexts, text(title))
	}

	return query
}
