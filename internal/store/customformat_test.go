package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func customFormat(t *testing.T, name string, conditions ...core.Condition) core.CustomFormat {
	t.Helper()

	format, err := core.NewCustomFormat(name, conditions)
	if err != nil {
		t.Fatal(err)
	}

	return format
}

func TestCustomFormatsRoundTrip(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	created, err := s.CreateCustomFormat(ctx, customFormat(t, "x265",
		core.Condition{Kind: core.ConditionVideoCodec, Value: "h265"},
		core.Condition{Kind: core.ConditionGroup, Value: "evo", Negate: true},
	))
	if err != nil {
		t.Fatalf("CreateCustomFormat() error = %v", err)
	}
	got, err := s.CustomFormat(ctx, created.ID)
	if err != nil || created.ID == 0 || !reflect.DeepEqual(got, created) {
		t.Errorf("CustomFormat() = %+v, %v; want what was created: %+v", got, err, created)
	}

	changed := customFormat(t, "HEVC", core.Condition{Kind: core.ConditionName, Value: `\bhevc\b`})
	changed.ID = created.ID
	if err := s.UpdateCustomFormat(ctx, changed); err != nil {
		t.Fatalf("UpdateCustomFormat() error = %v", err)
	}
	if _, err := s.CreateCustomFormat(ctx, customFormat(t, "Atmos", core.Condition{Kind: core.ConditionName, Value: "atmos"})); err != nil {
		t.Fatal(err)
	}
	all, err := s.CustomFormats(ctx)
	if err != nil || len(all) != 2 || all[0].Name != "Atmos" || !reflect.DeepEqual(all[1], changed) {
		t.Errorf("CustomFormats() = %+v, %v; want Atmos then the changed format", all, err)
	}

	if _, err := s.CreateCustomFormat(ctx, customFormat(t, "hevc", core.Condition{Kind: core.ConditionVideoCodec, Value: "h265"})); !errors.Is(err, core.ErrCustomFormatExists) {
		t.Errorf("CreateCustomFormat(taken name) error = %v, want %v", err, core.ErrCustomFormatExists)
	}
	missing := changed
	missing.ID = 42
	if err := s.UpdateCustomFormat(ctx, missing); !errors.Is(err, core.ErrCustomFormatNotFound) {
		t.Errorf("UpdateCustomFormat(unknown) error = %v, want %v", err, core.ErrCustomFormatNotFound)
	}
	if err := s.DeleteCustomFormat(ctx, 42); !errors.Is(err, core.ErrCustomFormatNotFound) {
		t.Errorf("DeleteCustomFormat(unknown) error = %v, want %v", err, core.ErrCustomFormatNotFound)
	}
}

func TestAProfileKeepsTheScoresOfItsFormats(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	x265, err := s.CreateCustomFormat(ctx, customFormat(t, "x265", core.Condition{Kind: core.ConditionVideoCodec, Value: "h265"}))
	if err != nil {
		t.Fatal(err)
	}
	words, err := s.CreateCustomFormat(ctx, customFormat(t, "Words", core.Condition{Kind: core.ConditionName, Value: "hdcam"}))
	if err != nil {
		t.Fatal(err)
	}

	scored, err := profile(t, "Scored").WithFormatScores(map[int64]int{x265.ID: 50, words.ID: -1000}, -10)
	if err != nil {
		t.Fatal(err)
	}
	created, err := s.CreateQualityProfile(ctx, scored)
	if err != nil {
		t.Fatalf("CreateQualityProfile() error = %v", err)
	}
	if got := findProfile(t, s, created.ID); !reflect.DeepEqual(got, created) {
		t.Errorf("QualityProfile() = %+v, want %+v", got, created)
	}

	// A score for a format that does not exist is refused, whole.
	unknown, err := created.WithFormatScores(map[int64]int{x265.ID: 10, 42: 5}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateQualityProfile(ctx, unknown); !errors.Is(err, core.ErrCustomFormatNotFound) {
		t.Errorf("UpdateQualityProfile(score of an unknown format) error = %v, want %v", err, core.ErrCustomFormatNotFound)
	}

	// A format that goes takes its score with it.
	if err := s.DeleteCustomFormat(ctx, words.ID); err != nil {
		t.Fatal(err)
	}
	if got := findProfile(t, s, created.ID); !reflect.DeepEqual(got.FormatScores, map[int64]int{x265.ID: 50}) || got.MinFormatScore != -10 {
		t.Errorf("after the format was deleted, the profile scores %v with a minimum of %d", got.FormatScores, got.MinFormatScore)
	}
}
