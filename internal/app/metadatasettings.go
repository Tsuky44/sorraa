package app

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

const settingMetadataLanguage = "metadata.language"

// DefaultMetadataLanguage is the language titles are written in until one is
// chosen: the one TMDb answers in when it is not asked for another.
const DefaultMetadataLanguage = "en-US"

// languageCode is a language as TMDb names it: an ISO 639-1 code, then
// optionally an ISO 3166-1 region, such as "fr" or "fr-FR".
var languageCode = regexp.MustCompile(`^[a-z]{2}(-[A-Z]{2})?$`)

// MetadataSettings is what the library is told about its metadata.
type MetadataSettings struct {
	// Language is the language titles, episode names and overviews are
	// written in, as a TMDb language code.
	Language string
}

// MetadataSettingsStore is the port to the library, for the media a change
// of language has to bring up to date.
type MetadataSettingsStore interface {
	ListMedia(ctx context.Context, kind core.MediaKind, search string, afterID int64, limit int) ([]core.Media, error)
}

// MetadataConfig is the use cases around the language of the metadata.
type MetadataConfig struct {
	settings SettingStore
	media    MetadataSettingsStore
	queue    JobQueue
	now      func() time.Time
}

// NewMetadataConfig wires the metadata settings to their ports.
func NewMetadataConfig(settings SettingStore, media MetadataSettingsStore, queue JobQueue, now func() time.Time) *MetadataConfig {
	return &MetadataConfig{settings: settings, media: media, queue: queue, now: now}
}

// Language returns the language of the metadata: what was chosen or, until
// then, DefaultMetadataLanguage. It is the source of the metadata client.
func (c *MetadataConfig) Language(ctx context.Context) (string, error) {
	value, found, err := c.settings.Setting(ctx, settingMetadataLanguage)
	if err != nil {
		return "", fmt.Errorf("metadata language: %w", err)
	}
	if !found || !languageCode.MatchString(value) {
		return DefaultMetadataLanguage, nil
	}

	return value, nil
}

// Settings returns the settings of the metadata.
func (c *MetadataConfig) Settings(ctx context.Context) (MetadataSettings, error) {
	language, err := c.Language(ctx)
	if err != nil {
		return MetadataSettings{}, err
	}

	return MetadataSettings{Language: language}, nil
}

// SetSettings changes the settings of the metadata. A new language is not
// waiting for the next periodic refresh: every media in the library is
// queued for one, so that titles and episode names are rewritten now.
func (c *MetadataConfig) SetSettings(ctx context.Context, settings MetadataSettings) (MetadataSettings, error) {
	if !languageCode.MatchString(settings.Language) {
		return MetadataSettings{}, fmt.Errorf("%w: %q is not a language code such as fr-FR", core.ErrInvalid, settings.Language)
	}
	previous, err := c.Language(ctx)
	if err != nil {
		return MetadataSettings{}, err
	}
	if err := c.settings.SetSetting(ctx, settingMetadataLanguage, settings.Language); err != nil {
		return MetadataSettings{}, fmt.Errorf("metadata language: %w", err)
	}
	if settings.Language == previous {
		return settings, nil
	}

	var after int64
	for {
		page, err := c.media.ListMedia(ctx, "", "", after, MaxPageSize)
		if err != nil {
			return MetadataSettings{}, fmt.Errorf("metadata language: list media: %w", err)
		}
		for _, media := range page {
			if err := c.queue.EnqueueJob(ctx, JobRefreshMedia, strconv.FormatInt(media.ID, 10), c.now()); err != nil {
				return MetadataSettings{}, fmt.Errorf("metadata language: queue refresh of media %d: %w", media.ID, err)
			}
			after = media.ID
		}
		if len(page) < MaxPageSize {
			return settings, nil
		}
	}
}
