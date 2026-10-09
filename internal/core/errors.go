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
	// ErrRootFolderNotFound reports a root folder that is not declared.
	ErrRootFolderNotFound = errors.New("root folder not found")
	// ErrRootFolderExists reports a path that is already a root folder.
	ErrRootFolderExists = errors.New("root folder already declared")
	// ErrRootFolderInUse reports a root folder that still holds a version of
	// a media.
	ErrRootFolderInUse = errors.New("root folder in use")
	// ErrQualityProfileNotFound reports a quality profile that does not exist.
	ErrQualityProfileNotFound = errors.New("quality profile not found")
	// ErrQualityProfileInUse reports a quality profile that a version of a
	// media still uses.
	ErrQualityProfileInUse = errors.New("quality profile in use")
	// ErrCustomFormatNotFound reports a custom format that does not exist.
	ErrCustomFormatNotFound = errors.New("custom format not found")
	// ErrCustomFormatExists reports a name another custom format has.
	ErrCustomFormatExists = errors.New("custom format name already used")
	// ErrVersionNotFound reports a version that its media does not have.
	ErrVersionNotFound = errors.New("version not found")
	// ErrQualityProfileExists reports a name another quality profile has.
	ErrQualityProfileExists = errors.New("quality profile name already used")
	// ErrFolderNotFound reports a path that is not a directory on disk.
	ErrFolderNotFound = errors.New("folder not found on disk")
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
