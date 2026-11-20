package app

import (
	"context"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// TitleSearcher is the port to a metadata source asked for the titles that
// go by a name.
type TitleSearcher interface {
	// Search returns the titles of one kind matching query, best match
	// first: a bounded list.
	Search(ctx context.Context, kind core.MediaKind, query string) ([]core.TitleMetadata, error)
}

// homonymsKept is how long what the metadata source says of the homonyms
// of a film is kept: films of a title come out seldom.
const homonymsKept = 24 * time.Hour

// homonymsEntry is what is known of the homonyms of one film.
type homonymsEntry struct {
	homonyms bool
	at       time.Time
}

// WithHomonymSearch makes the searches ask a metadata source whether
// another film goes by the title of a film, so that a release that gives
// no year is not taken for it when one does (core.RejectYearUnknown).
// Without it, no film has a homonym.
func (r *Releases) WithHomonymSearch(titles TitleSearcher) *Releases {
	r.titles = titles

	return r
}

// homonymsOf tells whether another film goes by the title of a film media.
// The answer of the source is kept a while; when the source cannot be
// asked, a homonym is taken to exist, the safe side, and it is asked again
// at the next search.
func (r *Releases) homonymsOf(ctx context.Context, media core.Media) bool {
	if r.titles == nil || media.Kind != core.MediaKindMovie {
		return false
	}
	now := r.now()
	r.mu.Lock()
	entry, known := r.homonyms[media.ID]
	r.mu.Unlock()
	if known && now.Sub(entry.at) < homonymsKept {
		return entry.homonyms
	}

	found, err := r.titles.Search(ctx, media.Kind, core.SearchText(media.Title))
	if err != nil {
		return true
	}
	homonyms := core.HasHomonym(media, found)
	r.mu.Lock()
	r.homonyms[media.ID] = homonymsEntry{homonyms: homonyms, at: now}
	r.mu.Unlock()

	return homonyms
}
