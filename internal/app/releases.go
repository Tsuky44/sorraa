package app

import (
	"context"
	"fmt"
	"path"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/parser"
)

// MaxReleaseNameLength is the longest release name read, in characters.
const MaxReleaseNameLength = 500

// ProfileReader is the port to one quality profile.
type ProfileReader interface {
	// QualityProfile returns core.ErrQualityProfileNotFound for an unknown
	// profile.
	QualityProfile(ctx context.Context, id int64) (core.QualityProfile, error)
}

// ReleaseEvaluation is what a release name says and what the engine decides
// of it under one quality profile.
type ReleaseEvaluation struct {
	Release  core.ReleaseInfo
	Decision core.Decision
}

// FormatLister is the port to the custom formats a profile may score.
type FormatLister interface {
	CustomFormats(ctx context.Context) ([]core.CustomFormat, error)
}

// Releases is the use cases around releases: reading their names and
// deciding which to take.
type Releases struct {
	profiles ProfileReader
	formats  FormatLister
	media    MediaReader
	indexers ReleaseSearcher
	memory   DecisionMemory
	library  LibraryTitles
	now      func() time.Time
	watch    *feedWatch
	titles   TitleSearcher

	// found remembers for a while what searches found (ADR 0015), and
	// homonyms what the metadata source said of the titles of films.
	mu       sync.Mutex
	found    map[string]foundEntry
	homonyms map[int64]homonymsEntry
}

// NewReleases wires the release use cases to their ports.
func NewReleases(
	profiles ProfileReader, formats FormatLister, media MediaReader, indexers ReleaseSearcher, memory DecisionMemory, library LibraryTitles,
	now func() time.Time,
) *Releases {
	return &Releases{
		profiles: profiles, formats: formats, media: media, indexers: indexers, memory: memory, library: library, now: now,
		found: map[string]foundEntry{}, homonyms: map[int64]homonymsEntry{},
	}
}

// EvaluationRequest is a release name to weigh against a quality profile.
type EvaluationRequest struct {
	Name      string
	ProfileID int64
	// Held is what the version already holds, or nil.
	Held *core.HeldFile
	// OriginalLanguage is the ISO 639-1 code of the language the title was
	// made in, or empty when unknown.
	OriginalLanguage string
}

// Evaluate reads a release name and decides whether a version using the
// given quality profile would take it. Nothing is searched, grabbed or
// stored: it shows how a choice is made.
func (r *Releases) Evaluate(ctx context.Context, request EvaluationRequest) (ReleaseEvaluation, error) {
	name, profileID, held := strings.TrimSpace(request.Name), request.ProfileID, request.Held
	original := strings.ToLower(strings.TrimSpace(request.OriginalLanguage))
	if length := utf8.RuneCountInString(name); length == 0 || length > MaxReleaseNameLength {
		return ReleaseEvaluation{}, fmt.Errorf("%w: a release name is 1 to %d characters long", core.ErrInvalid, MaxReleaseNameLength)
	}
	if held != nil {
		if !held.Quality.Valid() {
			return ReleaseEvaluation{}, fmt.Errorf("%w: unknown held quality %q", core.ErrInvalid, held.Quality)
		}
		held.Revision = max(held.Revision, 1)
	}
	profile, err := r.profiles.QualityProfile(ctx, profileID)
	if err != nil {
		return ReleaseEvaluation{}, fmt.Errorf("evaluate release: quality profile %d: %w", profileID, err)
	}

	formats, err := r.formats.CustomFormats(ctx)
	if err != nil {
		return ReleaseEvaluation{}, fmt.Errorf("evaluate release: custom formats: %w", err)
	}

	release := ReadReleaseName(name)
	target := core.Target{Profile: profile, Formats: formats, Held: held, OriginalLanguage: original}

	return ReleaseEvaluation{Release: release, Decision: core.Decide(target, release)}, nil
}

// candidateFiles reads what the names of files of a download, or of the
// folder of a media, say, and those of the folders they are in: a season
// folder places the episodes a file numbers alone.
func candidateFiles(files []core.DownloadedFile) []core.CandidateFile {
	folders := map[string]core.ReleaseInfo{}
	candidates := make([]core.CandidateFile, 0, len(files))
	for _, file := range files {
		base := path.Base(file.Path)
		candidate := core.CandidateFile{
			Path: file.Path, Source: file.Source, Size: file.Size, RemoteShareID: file.RemoteShareID,
			Info: ReadReleaseName(strings.TrimSuffix(base, path.Ext(base))),
		}
		if dir := path.Dir(file.Path); dir != "." {
			for _, name := range strings.Split(dir, "/") {
				// The files of a pack share their folders: each is read once.
				folder, read := folders[name]
				if !read {
					folder = ReadReleaseName(name)
					folders[name] = folder
				}
				candidate.Folders = append(candidate.Folders, folder)
			}
		}
		candidates = append(candidates, candidate)
	}

	return candidates
}

// ReadReleaseName reads what the name of a release says, in the terms of the
// domain.
func ReadReleaseName(name string) core.ReleaseInfo {
	parsed := parser.Parse(name)

	hdr := make([]string, 0, len(parsed.HDR))
	for _, format := range parsed.HDR {
		hdr = append(hdr, string(format))
	}
	languages := parsed.Languages
	if languages == nil {
		languages = []string{}
	}

	subtitles := parsed.SubtitleLanguages
	if subtitles == nil {
		subtitles = []string{}
	}

	return core.ReleaseInfo{
		SubtitleLanguages: subtitles,
		Name:              name,
		Title:             parsed.Title,
		Year:              parsed.Year,
		Seasons:           parsed.Seasons,
		Episodes:          parsed.Episodes,
		Absolute:          parsed.Absolute,
		Leading:           parsed.Leading,
		Counted:           parsed.Counted,
		Source:            core.Source(parsed.Source),
		Remux:             parsed.Remux,
		Light:             parsed.Light,
		Resolution:        parsed.Resolution,
		VideoCodec:        string(parsed.VideoCodec),
		AudioCodec:        string(parsed.AudioCodec),
		AudioChannels:     parsed.AudioChannels,
		HDR:               hdr,
		Languages:         languages,
		Edition:           parsed.Edition,
		StreamingService:  parsed.StreamingService,
		BitDepth:          parsed.BitDepth,
		FrenchVariant:     parsed.FrenchVariant,
		Group:             parsed.Group,
		Proper:            parsed.Proper,
		Repack:            parsed.Repack,
		Revision:          parsed.Revision,
		UnknownWords:      parsed.Unknown,
	}
}
