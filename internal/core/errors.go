package core

import "errors"

// Domain errors. The API maps each of them to one HTTP status and one stable
// problem code, in a single place.
var (
	// ErrInvalid reports input that can never be accepted as given.
	ErrInvalid = errors.New("invalid input")
	// ErrMediaNotFound reports a media that is not in the library.
	ErrMediaNotFound = errors.New("media not found")
	// ErrUnitNotFound reports a unit that its media does not have.
	ErrUnitNotFound = errors.New("unit not found")
	// ErrMediaExists reports a title that is already in the library.
	ErrMediaExists = errors.New("media already in library")
	// ErrTitleNotFound reports a title the metadata source does not know.
	ErrTitleNotFound = errors.New("title not found in metadata source")
	// ErrPosterNotFound reports a poster the metadata source does not have.
	ErrPosterNotFound = errors.New("poster not found")
	// ErrMetadataUnavailable reports a metadata source that cannot answer
	// now: unreachable, rate limited, misconfigured or failing.
	ErrMetadataUnavailable = errors.New("metadata source unavailable")
)
