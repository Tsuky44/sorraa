package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// The active search of what the feeds did not bring (EF-10): a pass looks,
// unit by unit, for the films and episodes that are out and wanted, and for
// the seasons that miss some of them (ADR 0072).
const (
	// JobSweepSearches runs a pass. Its key is empty for the periodic pass
	// and SweepGapKey after a feed dropped releases.
	JobSweepSearches = "searches.sweep"
	// SweepInterval is how often a pass runs.
	SweepInterval = 15 * time.Minute
	// SweepGapKey asks for a pass that forgets the waits: releases were
	// missed, whenever the units were last looked for.
	SweepGapKey = "gap"

	// JobSearchUnit looks for one unit, once it is out. Its key is
	// "<media id>:<unit id>".
	JobSearchUnit = "unit.search"

	// maxSweepSearches bounds the units one pass looks for: every one is a
	// call to each indexer, which have limits of their own on top.
	maxSweepSearches = 30
	sweepPageSize    = 200
)

// Why a unit is looked for, as the history says it.
const (
	triggerScheduled = "recherche planifiée"
	triggerFeedGap   = "trou dans le flux"
	triggerNewUnit   = "nouvel épisode"
)

// triggerOf is the stable code of why a unit is looked for, as a grab keeps
// it (ADR 0039).
func triggerOf(trigger string) core.GrabTrigger {
	switch trigger {
	case triggerFeedGap:
		return core.TriggerFeedGap
	case triggerNewUnit:
		return core.TriggerNewUnit
	}

	return core.TriggerScheduled
}

// SweepStore is the port to what is remembered of the searches of units.
type SweepStore interface {
	// UnitSearches returns the searches remembered for the units of a
	// media, by unit.
	UnitSearches(ctx context.Context, mediaID int64) (map[int64]core.UnitSearch, error)
	SaveUnitSearch(ctx context.Context, search core.UnitSearch) error
	ForgetUnitSearch(ctx context.Context, unitID int64) error
	// ResetUnitSearches makes every unit wait no longer than until at.
	ResetUnitSearches(ctx context.Context, at time.Time) error
}

// SweepLibrary is the port to the media of the library.
type SweepLibrary interface {
	// ListMedia returns up to limit media whose id is above afterID, with
	// their units, files and versions.
	ListMedia(ctx context.Context, kind core.MediaKind, search string, afterID int64, limit int) ([]core.Media, error)
	QualityProfiles(ctx context.Context) ([]core.QualityProfile, error)
}

// Sweeper looks for the films and episodes that are out and that the library
// does not hold (or holds below the cutoff of its profile), by itself, so
// that nothing depends on the feeds alone (EF-10). A unit that is not found
// is looked for less and less often.
type Sweeper struct {
	grabs   *Grabs
	library SweepLibrary
	state   SweepStore
	now     func() time.Time
	logger  *slog.Logger
}

// NewSweeper wires the sweeping of searches to its ports.
func NewSweeper(grabs *Grabs, library SweepLibrary, state SweepStore, now func() time.Time, logger *slog.Logger) *Sweeper {
	return &Sweeper{grabs: grabs, library: library, state: state, now: now, logger: logger}
}

// QueueUnitSearch asks for a unit to be looked for from the moment it is out
// (at, or right away when it already is).
func QueueUnitSearch(ctx context.Context, queue JobQueue, mediaID, unitID int64, at, now time.Time) error {
	if at.Before(now) {
		at = now
	}
	key := strconv.FormatInt(mediaID, 10) + ":" + strconv.FormatInt(unitID, 10)
	if err := queue.EnqueueJob(ctx, JobSearchUnit, key, at); err != nil {
		return fmt.Errorf("queue the search of unit %d: %w", unitID, err)
	}

	return nil
}

// candidate is a unit a pass may look for.
type candidate struct {
	mediaID, versionID int64
	target             core.ActiveTarget
	media              core.Media
}

// SweepJob is the handler of JobSweepSearches.
func (s *Sweeper) SweepJob(ctx context.Context, key string) error {
	trigger := triggerScheduled
	if key == SweepGapKey {
		trigger = triggerFeedGap
		if err := s.state.ResetUnitSearches(ctx, s.now()); err != nil {
			return fmt.Errorf("sweep searches: %w", err)
		}
	}

	return s.Sweep(ctx, trigger)
}

// Sweep looks for the units that are due, at most maxSweepSearches of them,
// one media after the other so that none starves the rest, what the library
// misses before what it would upgrade (ADR 0055). It stops early when the
// indexers cannot be asked or the download client takes nothing more.
func (s *Sweeper) Sweep(ctx context.Context, trigger string) error {
	queues, err := s.collect(ctx)
	if err != nil {
		return fmt.Errorf("sweep searches: %w", err)
	}

	missing, upgrades := splitUpgrades(queues)
	searched, stopped, err := s.sweepRound(ctx, missing, trigger, 0)
	if err == nil && !stopped {
		searched, _, err = s.sweepRound(ctx, upgrades, trigger, searched)
	}
	if searched > 0 {
		s.logger.InfoContext(ctx, "active search pass done", "trigger", trigger, "units", searched)
	}

	return err
}

// splitUpgrades parts the units of each media into those the library misses
// and those it would upgrade, each in its order.
func splitUpgrades(queues [][]candidate) (missing, upgrades [][]candidate) {
	for _, queue := range queues {
		var lacks, betters []candidate
		for _, c := range queue {
			if c.target.Upgrade {
				betters = append(betters, c)
			} else {
				lacks = append(lacks, c)
			}
		}
		if len(lacks) > 0 {
			missing = append(missing, lacks)
		}
		if len(betters) > 0 {
			upgrades = append(upgrades, betters)
		}
	}

	return missing, upgrades
}

// sweepRound looks for the units of the queues, one media after the other,
// until searched reaches maxSweepSearches. It returns the units searched so
// far, and true when a search could not be made: the next ones would not be
// either.
func (s *Sweeper) sweepRound(ctx context.Context, queues [][]candidate, trigger string, searched int) (int, bool, error) {
	for searched < maxSweepSearches {
		progressed := false
		for i := range queues {
			if len(queues[i]) == 0 {
				continue
			}
			if searched == maxSweepSearches {
				break
			}
			next := queues[i][0]
			queues[i] = queues[i][1:]
			progressed = true

			taken, err := s.takenSince(ctx, next)
			if err != nil {
				return searched, true, fmt.Errorf("sweep searches: %w", err)
			}
			if taken {
				continue
			}
			counted, err := s.search(ctx, next, trigger)
			if err != nil {
				return searched, true, err
			}
			if !counted {
				// Nothing could be asked: the next ones would not be either.
				return searched, true, nil
			}
			searched++
		}
		if !progressed {
			break
		}
	}

	return searched, false, nil
}

// collect returns, for each media with something to look for, its units in
// the order they are looked for.
func (s *Sweeper) collect(ctx context.Context) ([][]candidate, error) {
	now := s.now()
	profiles, err := s.profiles(ctx)
	if err != nil {
		return nil, err
	}
	var queues [][]candidate

	var after int64
	for {
		page, err := s.library.ListMedia(ctx, "", "", after, sweepPageSize)
		if err != nil {
			return nil, err
		}
		for _, media := range page {
			queue, err := s.candidates(ctx, media.WithProfiles(profileList(profiles)), profiles, now)
			if err != nil {
				return nil, err
			}
			if len(queue) > 0 {
				queues = append(queues, queue)
			}
		}
		if len(page) < sweepPageSize {
			return queues, nil
		}
		after = page[len(page)-1].ID
	}
}

func (s *Sweeper) candidates(ctx context.Context, media core.Media, profiles map[int64]core.QualityProfile, now time.Time) ([]candidate, error) {
	if !media.Monitored || len(media.Versions) == 0 {
		return nil, nil
	}
	version := media.Versions[0]
	profile, known := profiles[version.EffectiveQualityProfileID]
	if !known {
		return nil, nil
	}

	// Cheap first: most media have nothing to look for.
	if len(media.ActiveTargets(version.ID, profile, nil, nil, now)) == 0 {
		return nil, nil
	}
	searches, err := s.state.UnitSearches(ctx, media.ID)
	if err != nil {
		return nil, err
	}
	busy, err := s.grabs.busyUnits(ctx, media, version.ID)
	if err != nil {
		return nil, err
	}

	var queue []candidate
	for _, target := range media.ActiveTargets(version.ID, profile, busy, searches, now) {
		queue = append(queue, candidate{mediaID: media.ID, versionID: version.ID, target: target, media: media})
	}

	return queue, nil
}

// takenSince tells whether a download is under way for the unit of a
// candidate since the pass listed it: the season pack taken for an earlier
// episode, or a release the feeds brought meanwhile.
func (s *Sweeper) takenSince(ctx context.Context, c candidate) (bool, error) {
	busy, err := s.grabs.busyUnits(ctx, c.media, c.versionID)
	if err != nil {
		return false, err
	}
	for _, unit := range c.media.Units {
		if unit.ID == c.target.UnitID {
			return c.media.Busy(unit, busy), nil
		}
	}

	return false, nil
}

// profiles returns the quality profiles by identifier.
func (s *Sweeper) profiles(ctx context.Context) (map[int64]core.QualityProfile, error) {
	list, err := s.library.QualityProfiles(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]core.QualityProfile, len(list))
	for _, profile := range list {
		byID[profile.ID] = profile
	}

	return byID, nil
}

func profileList(byID map[int64]core.QualityProfile) []core.QualityProfile {
	list := make([]core.QualityProfile, 0, len(byID))
	for _, profile := range byID {
		list = append(list, profile)
	}

	return list
}

// busyUnits lists the units a download is under way or waits to be imported
// for.
func (g *Grabs) busyUnits(ctx context.Context, media core.Media, versionID int64) ([]int64, error) {
	grabs, err := g.store.Grabs(ctx, media.ID, 0, false, maxTracked)
	if err != nil {
		return nil, err
	}

	return searchBusyUnitsOf(media, grabs, versionID, g.now()), nil
}

// search looks for one unit. It reports false when the search could not be
// made at all (no indexer to ask, none answering, no download client): that
// is not the unit's doing, so it counts as no attempt.
func (s *Sweeper) search(ctx context.Context, c candidate, trigger string) (bool, error) {
	full, err := s.grabs.Full(ctx)
	if err != nil {
		return false, fmt.Errorf("sweep searches: %w", err)
	}
	if full {
		// Whatever it found would not be taken: the unit waits for a place,
		// unmarked, as when no indexer answers (ADR 0055).
		s.logger.InfoContext(ctx, "active search paused: download client at its limit", "trigger", trigger)

		return false, nil
	}

	request := ReleaseSearchRequest{MediaID: c.mediaID, UnitID: c.target.UnitID, VersionID: c.versionID}
	found, err := s.grabs.found.Search(ctx, request)
	switch {
	case ctx.Err() != nil:
		return false, ctx.Err()
	case errors.Is(err, core.ErrMediaNotFound), errors.Is(err, core.ErrUnitNotFound),
		errors.Is(err, core.ErrVersionNotFound), errors.Is(err, core.ErrQualityProfileNotFound):
		// What was to be looked for is gone: the next unit may still be there.
		return true, nil
	case err != nil:
		return false, fmt.Errorf("sweep searches: %w", err)
	}
	if !answered(found.Indexers) {
		s.logger.InfoContext(ctx, "active search paused: no indexer could be asked", "trigger", trigger)

		return false, nil
	}

	reason := reasonOf(trigger, c.target)
	if best, ok := takeable(c, found.Releases); ok {
		grab, err := s.grabs.take(ctx, best, choiceFor(triggerOf(trigger), best, found.Releases))
		switch {
		case errors.Is(err, core.ErrNoDownloadClient):
			s.logger.WarnContext(ctx, "active search paused: no download client", "trigger", trigger)

			return false, nil
		case errors.Is(err, core.ErrDownloadClientFull):
			s.logger.InfoContext(ctx, "active search paused: download client at its limit", "trigger", trigger)

			return false, nil
		case ctx.Err() != nil:
			return false, ctx.Err()
		case errors.Is(err, errUnderWay):
			// What it found is under way already, taken for another unit:
			// this one waits as after a search that found nothing.
			s.failed(ctx, c, reason, "la release trouvée est déjà en cours de téléchargement")
		case err != nil:
			s.logger.WarnContext(ctx, "release not taken", "media_id", c.mediaID, "unit_id", c.target.UnitID, "error", err)
			s.failed(ctx, c, reason, "la release n'a pas pu être prise")
		default:
			s.logger.InfoContext(ctx, "release taken", "media_id", c.mediaID, "unit_id", c.target.UnitID, "trigger", trigger, "release", grab.ReleaseName)
			if err := s.state.ForgetUnitSearch(ctx, c.target.UnitID); err != nil {
				s.logger.WarnContext(ctx, "search memory not cleared", "unit_id", c.target.UnitID, "error", err)
			}
		}

		return true, nil
	}

	s.failed(ctx, c, reason, releaseUnavailable)

	return true, nil
}

// takeable returns the release a pass takes from what a search found: the
// first one accepted. From the search of a season, only a pack of that season
// is (ADR 0072): an episode release found there is not weighed against the
// file held for its episode, which the search of the episode does.
func takeable(c candidate, releases []FoundRelease) (FoundRelease, bool) {
	for _, release := range releases {
		if !release.Decision.Accepted {
			break
		}
		if !c.target.Season {
			return release, true
		}
		if units := c.media.UnitsFor(release.Info); len(units) == 1 && units[0].ID == c.target.UnitID {
			return release, true
		}
	}

	return FoundRelease{}, false
}

// releaseUnavailable is what the history says of a search that found nothing
// the profile accepts: whoever follows a request reads it to know why the
// request waits.
const releaseUnavailable = core.ReleaseUnavailable

// failed remembers a search that took nothing and says why it ran, in the
// history.
func (s *Sweeper) failed(ctx context.Context, c candidate, reason, outcome string) {
	now := s.now()
	search := (core.UnitSearch{UnitID: c.target.UnitID, Attempts: c.target.Attempts, LastAt: c.target.LastAt}).Failed(now)
	if err := s.state.SaveUnitSearch(ctx, search); err != nil {
		s.logger.WarnContext(ctx, "search memory not saved", "unit_id", search.UnitID, "error", err)
	}
	s.grabs.record(ctx, core.Event{
		MediaID: c.mediaID, UnitID: c.target.UnitID, Kind: core.EventSearched, At: now,
		Message: fmt.Sprintf("%s (tentative %d) : %s, nouvelle tentative après le %s", reason, search.Attempts, outcome, search.NextAt.UTC().Format(time.RFC3339)),
	})
}

// answered reports whether at least one indexer answered the search.
func answered(results []IndexerResult) bool {
	for _, result := range results {
		if result.Failure == "" {
			return true
		}
	}

	return false
}

// reasonOf says why a unit is looked for.
func reasonOf(trigger string, target core.ActiveTarget) string {
	switch {
	case target.Season:
		return trigger + ", épisodes manquants de la saison"
	case target.Upgrade:
		return trigger + ", sous le seuil"
	}

	return trigger + ", manquant"
}

// SearchUnitJob is the handler of JobSearchUnit: the unit is out, it is
// looked for at once.
func (s *Sweeper) SearchUnitJob(ctx context.Context, key string) error {
	mediaPart, unitPart, ok := strings.Cut(key, ":")
	mediaID, mediaOK := mediaIDOf(mediaPart)
	unitID, unitOK := mediaIDOf(unitPart)
	if !ok || !mediaOK || !unitOK {
		s.logger.WarnContext(ctx, "unit search job without a unit", "job_key", key)

		return nil
	}

	media, err := s.grabs.media.Media(ctx, mediaID)
	if errors.Is(err, core.ErrMediaNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("search unit %d: %w", unitID, err)
	}
	profiles, err := s.profiles(ctx)
	if err != nil {
		return fmt.Errorf("search unit %d: %w", unitID, err)
	}
	queue, err := s.candidates(ctx, media, profiles, s.now())
	if err != nil {
		return fmt.Errorf("search unit %d: %w", unitID, err)
	}
	for _, c := range queue {
		if c.target.UnitID != unitID {
			continue
		}
		_, err := s.search(ctx, c, triggerNewUnit)

		return err
	}

	// Held, not monitored, not out or already waiting: nothing to do now,
	// the periodic pass takes over.
	return nil
}
