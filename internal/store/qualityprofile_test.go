package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

func profile(t *testing.T, name string, defaultFor ...core.MediaKind) core.QualityProfile {
	t.Helper()

	p, err := core.NewQualityProfile(name, []core.Quality{core.QualityWebDL1080p, core.QualityHDTV720p}, core.QualityWebDL1080p, true, defaultFor)
	if err != nil {
		t.Fatal(err)
	}

	return p
}

func findProfile(t *testing.T, s *store.Store, id int64) core.QualityProfile {
	t.Helper()

	got, err := s.QualityProfile(context.Background(), id)
	if err != nil {
		t.Fatalf("QualityProfile(%d) error = %v", id, err)
	}

	return got
}

func TestANewLibraryStartsWithProfiles(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))

	profiles, err := s.QualityProfiles(context.Background())
	if err != nil {
		t.Fatalf("QualityProfiles() error = %v", err)
	}

	var names []string
	for _, p := range profiles {
		names = append(names, p.Name)
		// What was seeded must be what the domain accepts.
		if _, err := core.NewQualityProfile(p.Name, p.Qualities, p.Cutoff, p.UpgradesAllowed, p.DefaultFor); err != nil {
			t.Errorf("seeded profile %q is not valid: %v", p.Name, err)
		}
	}
	if !slices.Equal(names, []string{"Any", "HD 1080p", "Ultra HD 2160p"}) {
		t.Errorf("seeded profiles = %v, by name", names)
	}
	if hd := profiles[1]; !slices.Equal(hd.DefaultFor, []core.MediaKind{core.MediaKindMovie, core.MediaKindSeries}) ||
		hd.Qualities[0] != core.QualityBluray1080p || len(hd.Qualities) != 8 {
		t.Errorf("HD 1080p = %+v, want the default of both kinds, Bluray 1080p first", hd)
	}
}

func TestQualityProfilesRoundTrip(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	created, err := s.CreateQualityProfile(ctx, profile(t, "Mine", core.MediaKindMovie))
	if err != nil {
		t.Fatalf("CreateQualityProfile() error = %v", err)
	}
	if got := findProfile(t, s, created.ID); created.ID == 0 || !reflect.DeepEqual(got, created) {
		t.Errorf("QualityProfile() = %+v, want what was created: %+v", got, created)
	}
	// The kind was taken over from the seeded default.
	if hd := findProfile(t, s, 1); !slices.Equal(hd.DefaultFor, []core.MediaKind{core.MediaKindSeries}) {
		t.Errorf("HD 1080p is the default for %v, want series only", hd.DefaultFor)
	}

	changed, err := core.NewQualityProfile("Mine, better", []core.Quality{core.QualityRemux2160p, core.QualityWebDL1080p, core.QualityDVD},
		core.QualityWebDL1080p, false, []core.MediaKind{core.MediaKindSeries})
	if err != nil {
		t.Fatal(err)
	}
	if changed, err = changed.WithLanguages([]string{"fr", "en"}, true); err != nil {
		t.Fatal(err)
	}
	changed.ID = created.ID
	if err := s.UpdateQualityProfile(ctx, changed); err != nil {
		t.Fatalf("UpdateQualityProfile() error = %v", err)
	}
	if got := findProfile(t, s, created.ID); !reflect.DeepEqual(got, changed) {
		t.Errorf("QualityProfile() after update = %+v, want %+v", got, changed)
	}

	if err := s.DeleteQualityProfile(ctx, created.ID); err != nil {
		t.Fatalf("DeleteQualityProfile() error = %v", err)
	}
	if _, err := s.QualityProfile(ctx, created.ID); !errors.Is(err, core.ErrQualityProfileNotFound) {
		t.Errorf("QualityProfile() of a deleted profile error = %v, want %v", err, core.ErrQualityProfileNotFound)
	}
}

func TestQualityProfileErrors(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	// Names are told apart whatever their case.
	if _, err := s.CreateQualityProfile(ctx, profile(t, "hd 1080P")); !errors.Is(err, core.ErrQualityProfileExists) {
		t.Errorf("CreateQualityProfile(taken name) error = %v, want %v", err, core.ErrQualityProfileExists)
	}

	missing := profile(t, "Missing")
	missing.ID = 42
	if err := s.UpdateQualityProfile(ctx, missing); !errors.Is(err, core.ErrQualityProfileNotFound) {
		t.Errorf("UpdateQualityProfile(unknown) error = %v, want %v", err, core.ErrQualityProfileNotFound)
	}
	taken := profile(t, "Any")
	taken.ID = 1
	if err := s.UpdateQualityProfile(ctx, taken); !errors.Is(err, core.ErrQualityProfileExists) {
		t.Errorf("UpdateQualityProfile(taken name) error = %v, want %v", err, core.ErrQualityProfileExists)
	}
	// A refused update leaves the profile whole.
	if hd := findProfile(t, s, 1); hd.Name != "HD 1080p" || len(hd.Qualities) != 8 {
		t.Errorf("HD 1080p after a refused update = %+v", hd)
	}
	if err := s.DeleteQualityProfile(ctx, 42); !errors.Is(err, core.ErrQualityProfileNotFound) {
		t.Errorf("DeleteQualityProfile(unknown) error = %v, want %v", err, core.ErrQualityProfileNotFound)
	}
}

func TestReleaseRulesRoundTrip(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	// A seeded profile was written before the ranking rules existed: it
	// follows their defaults (ADR 0034).
	if seeded := findProfile(t, s, 1); seeded.Rules.PackForEpisode != core.PackAfterEpisodes || seeded.Rules.PreferredProtocol != "" {
		t.Errorf("seeded rules = %+v, want a pack after the episodes and no preferred protocol", seeded.Rules)
	}

	rules := core.DefaultReleaseRules()
	rules.PreferredProtocol = core.DownloadUsenet
	rules.PackForEpisode = core.PackRejected
	rules.SizeLimits = []core.SizeLimit{{Quality: core.QualityWebDL1080p, MaxPerMinute: 200, PreferredPerMinute: 60}}
	mine, err := profile(t, "Ranked").WithRules(rules)
	if err != nil {
		t.Fatal(err)
	}
	created, err := s.CreateQualityProfile(ctx, mine)
	if err != nil {
		t.Fatalf("CreateQualityProfile() error = %v", err)
	}
	if got := findProfile(t, s, created.ID); !reflect.DeepEqual(got.Rules, rules) {
		t.Errorf("rules = %+v, want %+v", got.Rules, rules)
	}
}
