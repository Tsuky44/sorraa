package core

import (
	"fmt"
	"regexp"
	"strings"
)

// imdbID is how IMDb numbers titles: "tt" and seven to ten digits.
var imdbID = regexp.MustCompile(`^tt\d{7,10}$`)

// TitleRef names a title by one of the numbers a source gives it. Exactly
// one field is set: a companion knows a title by the number it has, and the
// others are looked up.
type TitleRef struct {
	TMDBID int64
	// TVDBID names a series; TVDB numbers are not used for films.
	TVDBID int64
	IMDBID string
}

// Normalize checks that the reference names a title of the kind by exactly
// one number, and returns it with the IMDb number in lower case. It returns
// an error wrapping ErrInvalid otherwise.
func (r TitleRef) Normalize(kind MediaKind) (TitleRef, error) {
	r.IMDBID = strings.ToLower(strings.TrimSpace(r.IMDBID))
	given := 0
	for _, set := range []bool{r.TMDBID != 0, r.TVDBID != 0, r.IMDBID != ""} {
		if set {
			given++
		}
	}

	switch {
	case !kind.Valid():
		return TitleRef{}, fmt.Errorf("%w: unknown kind %q", ErrInvalid, kind)
	case given != 1:
		return TitleRef{}, fmt.Errorf("%w: name the title by exactly one of tmdbId, tvdbId and imdbId", ErrInvalid)
	case r.TMDBID < 0 || r.TVDBID < 0:
		return TitleRef{}, fmt.Errorf("%w: a title number must be positive", ErrInvalid)
	case r.TVDBID != 0 && kind != MediaKindSeries:
		return TitleRef{}, fmt.Errorf("%w: a TVDB number names a series, not a %s", ErrInvalid, kind)
	case r.IMDBID != "" && !imdbID.MatchString(r.IMDBID):
		return TitleRef{}, fmt.Errorf("%w: %q is not an IMDb number (tt followed by digits)", ErrInvalid, r.IMDBID)
	}

	return r, nil
}
