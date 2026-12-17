package store

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// What a grab and an event keep of why things happened (ADR 0039), as JSON.
// The shapes are the store's own, so that a change of the domain types does
// not invalidate what is stored: a field added later reads as its zero.

type decisionJSON struct {
	Accepted     bool             `json:"accepted"`
	Upgrade      bool             `json:"upgrade,omitempty"`
	Quality      string           `json:"quality,omitempty"`
	QualityRank  int              `json:"qualityRank,omitempty"`
	QualityCount int              `json:"qualityCount,omitempty"`
	Revision     int              `json:"revision,omitempty"`
	Language     string           `json:"language,omitempty"`
	Multilingual bool             `json:"multilingual,omitempty"`
	Formats      []fullFormatJSON `json:"formats,omitempty"`
	FormatScore  int              `json:"formatScore,omitempty"`
	// FileFormatScore is kept when it differs from FormatScore (ADR 0060).
	FileFormatScore   *int                `json:"fileFormatScore,omitempty"`
	AfterEpisodes     bool                `json:"afterEpisodes,omitempty"`
	Health            string              `json:"health,omitempty"`
	SizeFit           string              `json:"sizeFit,omitempty"`
	PerMinute         float64             `json:"perMinute,omitempty"`
	IdealPerMinute    float64             `json:"idealPerMinute,omitempty"`
	IndexerPriority   int                 `json:"indexerPriority,omitempty"`
	Protocol          string              `json:"protocol,omitempty"`
	ProtocolPreferred bool                `json:"protocolPreferred,omitempty"`
	Episodes          []episodeJSON       `json:"episodes,omitempty"`
	Rejections        []fullRejectionJSON `json:"rejections,omitempty"`
}

type fullFormatJSON struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Score     int    `json:"score"`
	Ladder    string `json:"ladder,omitempty"`
	Forbidden bool   `json:"forbidden,omitempty"`
}

type episodeJSON struct {
	Episode int    `json:"episode"`
	Change  string `json:"change"`
	Held    string `json:"held,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

type fullRejectionJSON struct {
	Reason  string  `json:"reason"`
	Quality string  `json:"quality,omitempty"`
	Cutoff  string  `json:"cutoff,omitempty"`
	Score   int     `json:"score,omitempty"`
	Minimum int     `json:"minimum,omitempty"`
	Format  string  `json:"format,omitempty"`
	Actual  float64 `json:"actual,omitempty"`
	Limit   float64 `json:"limit,omitempty"`
	// Until is Unix seconds; 0 when none.
	Until int64  `json:"until,omitempty"`
	Pause string `json:"pause,omitempty"`
}

type heldJSON struct {
	Quality           string   `json:"quality"`
	Revision          int      `json:"revision,omitempty"`
	Languages         []string `json:"languages,omitempty"`
	SubtitleLanguages []string `json:"subtitleLanguages,omitempty"`
	FormatScore       int      `json:"formatScore,omitempty"`
}

type profileTermsJSON struct {
	Name               string `json:"name,omitempty"`
	Cutoff             string `json:"cutoff,omitempty"`
	UpgradesAllowed    bool   `json:"upgradesAllowed,omitempty"`
	MinFormatScore     int    `json:"minFormatScore,omitempty"`
	FormatScoreCutoff  int    `json:"formatScoreCutoff,omitempty"`
	MinFormatScoreGain int    `json:"minFormatScoreGain,omitempty"`
}

type alternativeJSON struct {
	ReleaseName string       `json:"releaseName"`
	Indexer     string       `json:"indexer,omitempty"`
	Size        int64        `json:"size,omitempty"`
	Seeders     int          `json:"seeders,omitempty"`
	Decision    decisionJSON `json:"decision"`
	Behind      string       `json:"behind,omitempty"`
}

type grabRefJSON struct {
	ID          int64  `json:"id"`
	ReleaseName string `json:"releaseName"`
}

type choiceJSON struct {
	Trigger  string            `json:"trigger"`
	RetryOf  *grabRefJSON      `json:"retryOf,omitempty"`
	Decision decisionJSON      `json:"decision"`
	Profile  profileTermsJSON  `json:"profile"`
	Held     *heldJSON         `json:"held,omitempty"`
	Gains    []string          `json:"gains,omitempty"`
	Weighed  int               `json:"weighed,omitempty"`
	Accepted int               `json:"accepted,omitempty"`
	Others   []alternativeJSON `json:"others,omitempty"`
}

type replacementJSON struct {
	File     heldJSON  `json:"file"`
	Replaced *heldJSON `json:"replaced,omitempty"`
	Gains    []string  `json:"gains,omitempty"`
}

type failureJSON struct {
	Blocklisted   bool `json:"blocklisted"`
	SearchedAgain bool `json:"searchedAgain"`
}

// renameJSON is one file a renamed event moved (ADR 0069).
type renameJSON struct {
	Unit int64  `json:"unit,omitempty"`
	From string `json:"from"`
	To   string `json:"to"`
}

// eventDetailJSON is the detail of an event: one key per kind of detail.
type eventDetailJSON struct {
	Choice      *choiceJSON      `json:"choice,omitempty"`
	Replacement *replacementJSON `json:"replacement,omitempty"`
	Failure     *failureJSON     `json:"failure,omitempty"`
	// Grab and Size are the grab of the release and its size (ADR 0053).
	Grab int64 `json:"grab,omitempty"`
	Size int64 `json:"size,omitempty"`
	// Renames are the files a renamed event moved (ADR 0069).
	Renames []renameJSON `json:"renames,omitempty"`
	// Bulk tells an event of a run over the library; LibraryRename is
	// what a rename of the library came to (ADR 0075), LibraryTidy what a
	// removal of tidy findings came to (ADR 0076).
	Bulk          bool               `json:"bulk,omitempty"`
	LibraryRename *libraryRenameJSON `json:"libraryRename,omitempty"`
	LibraryTidy   *libraryTidyJSON   `json:"libraryTidy,omitempty"`
	// ExistingImport is what an import of existing folders came to (ADR
	// 0078).
	ExistingImport *existingImportJSON `json:"existingImport,omitempty"`
}

// existingImportJSON is what an import of existing folders came to (ADR
// 0078).
type existingImportJSON struct {
	StartedAt time.Time        `json:"startedAt"`
	Titles    int              `json:"titles"`
	Created   int              `json:"created"`
	Files     int              `json:"files"`
	Skipped   int              `json:"skipped"`
	Bytes     int64            `json:"bytes"`
	ElapsedMs int64            `json:"elapsedMs"`
	Named     []namedCountJSON `json:"named,omitempty"`
	Qualities []namedCountJSON `json:"qualities,omitempty"`
}

type namedCountJSON struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func toNamedCounts(counts []core.NamedCount) []namedCountJSON {
	out := make([]namedCountJSON, 0, len(counts))
	for _, count := range counts {
		out = append(out, namedCountJSON(count))
	}

	return out
}

func fromNamedCounts(counts []namedCountJSON) []core.NamedCount {
	out := make([]core.NamedCount, 0, len(counts))
	for _, count := range counts {
		out = append(out, core.NamedCount(count))
	}

	return out
}

// libraryTidyJSON is what a removal of tidy findings came to (ADR 0076).
type libraryTidyJSON struct {
	StartedAt  time.Time `json:"startedAt"`
	Stopped    bool      `json:"stopped,omitempty"`
	Permanent  bool      `json:"permanent,omitempty"`
	Total      int       `json:"total"`
	Deleted    int       `json:"deleted"`
	Replaced   int       `json:"replaced"`
	Failed     int       `json:"failed"`
	BytesFreed int64     `json:"bytesFreed"`
	ElapsedMs  int64     `json:"elapsedMs"`
	Titles     []string  `json:"titles,omitempty"`
	Failures   []string  `json:"failures,omitempty"`
}

// libraryRenameJSON is what a rename of the library came to (ADR 0075).
type libraryRenameJSON struct {
	StartedAt time.Time `json:"startedAt"`
	Stopped   bool      `json:"stopped,omitempty"`
	Total     int       `json:"total"`
	Renamed   int       `json:"renamed"`
	Failed    int       `json:"failed"`
	Movies    int       `json:"movies"`
	Series    int       `json:"series"`
	Episodes  int       `json:"episodes"`
	ElapsedMs int64     `json:"elapsedMs"`
	Failures  []string  `json:"failures,omitempty"`
}

// encodeChoice writes a choice as kept by a grab; empty for none.
func encodeChoice(choice *core.Choice) (string, error) {
	if choice == nil {
		return "", nil
	}
	encoded, err := json.Marshal(toChoiceJSON(*choice))
	if err != nil {
		return "", fmt.Errorf("encode choice: %w", err)
	}

	return string(encoded), nil
}

// decodeChoice reads a choice kept by a grab. A choice that cannot be read
// is treated as none: it explains, it decides nothing.
func decodeChoice(stored string) *core.Choice {
	if stored == "" {
		return nil
	}
	var choice choiceJSON
	if err := json.Unmarshal([]byte(stored), &choice); err != nil {
		return nil
	}
	decoded := fromChoiceJSON(choice)

	return &decoded
}

// encodeEventDetail writes what an event keeps; empty for nothing.
func encodeEventDetail(event core.Event) (string, error) {
	detail := eventDetailJSON{Grab: event.GrabID, Size: event.Size}
	if event.Choice != nil {
		choice := toChoiceJSON(*event.Choice)
		detail.Choice = &choice
	}
	if event.Replacement != nil {
		replacement := replacementJSON{
			File: toHeldJSON(event.Replacement.File), Replaced: toHeldPointer(event.Replacement.Replaced), Gains: gainStrings(event.Replacement.Gains),
		}
		detail.Replacement = &replacement
	}
	if event.Failure != nil {
		detail.Failure = &failureJSON{Blocklisted: event.Failure.Blocklisted, SearchedAgain: event.Failure.SearchedAgain}
	}
	for _, file := range event.Renames {
		detail.Renames = append(detail.Renames, renameJSON{Unit: file.UnitID, From: file.From, To: file.To})
	}
	detail.Bulk = event.Bulk
	if summary := event.LibraryRename; summary != nil {
		detail.LibraryRename = &libraryRenameJSON{
			StartedAt: summary.StartedAt.UTC(), Stopped: summary.Stopped, Total: summary.Total, Renamed: summary.Renamed, Failed: summary.Failed,
			Movies: summary.Movies, Series: summary.Series, Episodes: summary.Episodes, ElapsedMs: summary.Elapsed.Milliseconds(),
			Failures: summary.Failures,
		}
	}
	if summary := event.LibraryTidy; summary != nil {
		detail.LibraryTidy = &libraryTidyJSON{
			StartedAt: summary.StartedAt.UTC(), Stopped: summary.Stopped, Permanent: summary.Permanent, Total: summary.Total,
			Deleted: summary.Deleted, Replaced: summary.Replaced, Failed: summary.Failed, BytesFreed: summary.BytesFreed,
			ElapsedMs: summary.Elapsed.Milliseconds(), Titles: summary.Titles, Failures: summary.Failures,
		}
	}
	if summary := event.ExistingImport; summary != nil {
		detail.ExistingImport = &existingImportJSON{
			StartedAt: summary.StartedAt.UTC(), Titles: summary.Titles, Created: summary.Created, Files: summary.Files,
			Skipped: summary.Skipped, Bytes: summary.Bytes, ElapsedMs: summary.Elapsed.Milliseconds(),
			Named: toNamedCounts(summary.Named), Qualities: toNamedCounts(summary.Qualities),
		}
	}
	if detail.Choice == nil && detail.Replacement == nil && detail.Failure == nil && detail.Grab == 0 && detail.Size == 0 && len(detail.Renames) == 0 &&
		!detail.Bulk && detail.LibraryRename == nil && detail.LibraryTidy == nil && detail.ExistingImport == nil {
		return "", nil
	}
	encoded, err := json.Marshal(detail)
	if err != nil {
		return "", fmt.Errorf("encode event detail: %w", err)
	}

	return string(encoded), nil
}

// decodeEventDetail fills an event with what it keeps. A detail that cannot
// be read is left out.
func decodeEventDetail(stored string, event *core.Event) {
	if stored == "" {
		return
	}
	var detail eventDetailJSON
	if err := json.Unmarshal([]byte(stored), &detail); err != nil {
		return
	}
	event.GrabID, event.Size = detail.Grab, detail.Size
	if detail.Choice != nil {
		choice := fromChoiceJSON(*detail.Choice)
		event.Choice = &choice
	}
	if detail.Replacement != nil {
		event.Replacement = &core.Replacement{
			File: fromHeldJSON(detail.Replacement.File), Replaced: fromHeldPointer(detail.Replacement.Replaced), Gains: gainsOf(detail.Replacement.Gains),
		}
	}
	if detail.Failure != nil {
		event.Failure = &core.FailureOutcome{Blocklisted: detail.Failure.Blocklisted, SearchedAgain: detail.Failure.SearchedAgain}
	}
	for _, file := range detail.Renames {
		event.Renames = append(event.Renames, core.RenamedFile{UnitID: file.Unit, From: file.From, To: file.To})
	}
	event.Bulk = detail.Bulk
	if summary := detail.LibraryRename; summary != nil {
		event.LibraryRename = &core.LibraryRenameSummary{
			StartedAt: summary.StartedAt, Stopped: summary.Stopped, Done: summary.Renamed + summary.Failed, Total: summary.Total,
			Renamed: summary.Renamed, Failed: summary.Failed, Movies: summary.Movies, Series: summary.Series, Episodes: summary.Episodes,
			Elapsed: time.Duration(summary.ElapsedMs) * time.Millisecond, Failures: summary.Failures,
		}
	}
	if summary := detail.LibraryTidy; summary != nil {
		event.LibraryTidy = &core.LibraryTidySummary{
			StartedAt: summary.StartedAt, Stopped: summary.Stopped, Permanent: summary.Permanent,
			Done: summary.Deleted + summary.Failed, Total: summary.Total, Deleted: summary.Deleted, Replaced: summary.Replaced,
			Failed: summary.Failed, BytesFreed: summary.BytesFreed, Elapsed: time.Duration(summary.ElapsedMs) * time.Millisecond,
			Titles: summary.Titles, Failures: summary.Failures,
		}
	}
	if summary := detail.ExistingImport; summary != nil {
		event.ExistingImport = &core.ExistingImportSummary{
			StartedAt: summary.StartedAt, Titles: summary.Titles, Created: summary.Created, Files: summary.Files,
			Skipped: summary.Skipped, Bytes: summary.Bytes, Elapsed: time.Duration(summary.ElapsedMs) * time.Millisecond,
			Named: fromNamedCounts(summary.Named), Qualities: fromNamedCounts(summary.Qualities),
		}
	}
}

func toChoiceJSON(choice core.Choice) choiceJSON {
	out := choiceJSON{
		Trigger:  string(choice.Trigger),
		Decision: toDecisionJSON(choice.Decision),
		Profile: profileTermsJSON{
			Name: choice.Profile.Name, Cutoff: string(choice.Profile.Cutoff), UpgradesAllowed: choice.Profile.UpgradesAllowed,
			MinFormatScore: choice.Profile.MinFormatScore, FormatScoreCutoff: choice.Profile.FormatScoreCutoff,
			MinFormatScoreGain: choice.Profile.MinFormatScoreGain,
		},
		Held:     toHeldPointer(choice.Held),
		Gains:    gainStrings(choice.Gains),
		Weighed:  choice.Weighed,
		Accepted: choice.Accepted,
	}
	if choice.RetryOf != nil {
		out.RetryOf = &grabRefJSON{ID: choice.RetryOf.ID, ReleaseName: choice.RetryOf.ReleaseName}
	}
	for _, other := range choice.Others {
		out.Others = append(out.Others, alternativeJSON{
			ReleaseName: other.ReleaseName, Indexer: other.Indexer, Size: other.Size, Seeders: other.Seeders,
			Decision: toDecisionJSON(other.Decision), Behind: string(other.Behind),
		})
	}

	return out
}

func fromChoiceJSON(stored choiceJSON) core.Choice {
	choice := core.Choice{
		Trigger:  core.GrabTrigger(stored.Trigger),
		Decision: fromDecisionJSON(stored.Decision),
		Profile: core.ProfileTerms{
			Name: stored.Profile.Name, Cutoff: core.Quality(stored.Profile.Cutoff), UpgradesAllowed: stored.Profile.UpgradesAllowed,
			MinFormatScore: stored.Profile.MinFormatScore, FormatScoreCutoff: stored.Profile.FormatScoreCutoff,
			MinFormatScoreGain: stored.Profile.MinFormatScoreGain,
		},
		Held:     fromHeldPointer(stored.Held),
		Gains:    gainsOf(stored.Gains),
		Weighed:  stored.Weighed,
		Accepted: stored.Accepted,
	}
	if stored.RetryOf != nil {
		choice.RetryOf = &core.GrabRef{ID: stored.RetryOf.ID, ReleaseName: stored.RetryOf.ReleaseName}
	}
	for _, other := range stored.Others {
		choice.Others = append(choice.Others, core.Alternative{
			ReleaseName: other.ReleaseName, Indexer: other.Indexer, Size: other.Size, Seeders: other.Seeders,
			Decision: fromDecisionJSON(other.Decision), Behind: core.RankCriterion(other.Behind),
		})
	}

	return choice
}

func toDecisionJSON(decision core.Decision) decisionJSON {
	out := decisionJSON{
		Accepted: decision.Accepted, Upgrade: decision.Upgrade, Quality: string(decision.Quality),
		QualityRank: decision.QualityRank, QualityCount: decision.QualityCount, Revision: decision.Revision,
		Language: string(decision.Language), Multilingual: decision.Multilingual, FormatScore: decision.FormatScore,
		AfterEpisodes: decision.AfterEpisodes, Health: string(decision.Health), SizeFit: string(decision.SizeFit),
		PerMinute: decision.PerMinute, IdealPerMinute: decision.IdealPerMinute, IndexerPriority: decision.IndexerPriority,
		Protocol: string(decision.Protocol), ProtocolPreferred: decision.ProtocolPreferred,
	}
	if decision.FileFormatScore != decision.FormatScore {
		out.FileFormatScore = &decision.FileFormatScore
	}
	for _, format := range decision.Formats {
		out.Formats = append(out.Formats, fullFormatJSON{
			ID: format.ID, Name: format.Name, Score: format.Score, Ladder: format.Ladder, Forbidden: format.Forbidden,
		})
	}
	for _, episode := range decision.Episodes {
		out.Episodes = append(out.Episodes, episodeJSON{
			Episode: episode.Episode, Change: string(episode.Change), Held: string(episode.Held), Reason: string(episode.Reason),
		})
	}
	for _, rejection := range decision.Rejections {
		out.Rejections = append(out.Rejections, fullRejectionJSON{
			Reason: string(rejection.Reason), Quality: string(rejection.Quality), Cutoff: string(rejection.Cutoff),
			Score: rejection.Score, Minimum: rejection.Minimum, Format: rejection.Format, Actual: rejection.Actual,
			Limit: rejection.Limit, Until: unixOrZero(rejection.Until), Pause: string(rejection.Pause),
		})
	}

	return out
}

func fromDecisionJSON(stored decisionJSON) core.Decision {
	decision := core.Decision{
		Accepted: stored.Accepted, Upgrade: stored.Upgrade, Quality: core.Quality(stored.Quality),
		QualityRank: stored.QualityRank, QualityCount: stored.QualityCount, Revision: stored.Revision,
		Language: core.LanguageMatch(stored.Language), Multilingual: stored.Multilingual, FormatScore: stored.FormatScore,
		AfterEpisodes: stored.AfterEpisodes, Health: core.SeedHealth(stored.Health), SizeFit: core.SizeFit(stored.SizeFit),
		PerMinute: stored.PerMinute, IdealPerMinute: stored.IdealPerMinute, IndexerPriority: stored.IndexerPriority,
		Protocol: core.DownloadProtocol(stored.Protocol), ProtocolPreferred: stored.ProtocolPreferred,
	}
	decision.FileFormatScore = fileScore(stored.FormatScore, stored.FileFormatScore)
	for _, format := range stored.Formats {
		decision.Formats = append(decision.Formats, core.FormatMatch{
			ID: format.ID, Name: format.Name, Score: format.Score, Ladder: format.Ladder, Forbidden: format.Forbidden,
		})
	}
	for _, episode := range stored.Episodes {
		decision.Episodes = append(decision.Episodes, core.EpisodeVerdict{
			Episode: episode.Episode, Change: core.EpisodeChange(episode.Change), Held: core.Quality(episode.Held),
			Reason: core.RejectionReason(episode.Reason),
		})
	}
	for _, rejection := range stored.Rejections {
		out := core.Rejection{
			Reason: core.RejectionReason(rejection.Reason), Quality: core.Quality(rejection.Quality), Cutoff: core.Quality(rejection.Cutoff),
			Score: rejection.Score, Minimum: rejection.Minimum, Format: rejection.Format, Actual: rejection.Actual,
			Limit: rejection.Limit, Pause: core.UpgradePauseReason(rejection.Pause),
		}
		if rejection.Until != 0 {
			out.Until = time.Unix(rejection.Until, 0).UTC()
		}
		decision.Rejections = append(decision.Rejections, out)
	}

	return decision
}

func toHeldJSON(held core.HeldFile) heldJSON {
	return heldJSON{
		Quality: string(held.Quality), Revision: held.Revision, Languages: held.Languages,
		SubtitleLanguages: held.SubtitleLanguages, FormatScore: held.FormatScore,
	}
}

func toHeldPointer(held *core.HeldFile) *heldJSON {
	if held == nil {
		return nil
	}
	out := toHeldJSON(*held)

	return &out
}

func fromHeldJSON(stored heldJSON) core.HeldFile {
	return core.HeldFile{
		Quality: core.Quality(stored.Quality), Revision: stored.Revision, Languages: stored.Languages,
		SubtitleLanguages: stored.SubtitleLanguages, FormatScore: stored.FormatScore,
	}
}

func fromHeldPointer(stored *heldJSON) *core.HeldFile {
	if stored == nil {
		return nil
	}
	held := fromHeldJSON(*stored)

	return &held
}

func gainStrings(gains []core.UpgradeGain) []string {
	out := make([]string, 0, len(gains))
	for _, gain := range gains {
		out = append(out, string(gain))
	}
	if len(out) == 0 {
		return nil
	}

	return out
}

func gainsOf(stored []string) []core.UpgradeGain {
	var gains []core.UpgradeGain
	for _, gain := range stored {
		gains = append(gains, core.UpgradeGain(gain))
	}

	return gains
}
