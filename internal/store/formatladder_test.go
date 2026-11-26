package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestFormatLadderRoundTrip(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	size := func(name, bounds string) core.CustomFormat {
		return customFormat(t, name, core.Condition{Kind: core.ConditionSize, Value: bounds})
	}
	ladder, tiers, err := s.SaveFormatLadder(ctx, core.FormatLadder{Name: "Size", PerEpisode: true},
		[]core.CustomFormat{size("Light", "0-5"), size("Heavy", "5-")})
	if err != nil {
		t.Fatalf("SaveFormatLadder() error = %v", err)
	}
	if ladder.ID == 0 || len(tiers) != 2 || tiers[0].ID == 0 || tiers[1].Position != 1 || !tiers[1].PerEpisode || tiers[1].LadderName != "Size" {
		t.Fatalf("SaveFormatLadder() = %+v, %+v; want a stored ladder of two tiers", ladder, tiers)
	}

	// The tiers are among the formats, with what their ladder says, and a
	// profile scores or forbids them like any format.
	all, err := s.CustomFormats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byName := func(a, b core.CustomFormat) int { return a.Position - b.Position }
	slices.SortFunc(all, byName)
	if !reflect.DeepEqual(all, tiers) {
		t.Errorf("CustomFormats() =\n%+v\nwant the tiers\n%+v", all, tiers)
	}

	profile, err := core.NewQualityProfile("HD", []core.Quality{core.QualityWebDL1080p}, "", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if profile, err = profile.WithFormatScores(map[int64]int{tiers[0].ID: 800}, 200); err != nil {
		t.Fatal(err)
	}
	if profile, err = profile.WithFormatThresholds(2800, 50, []int64{tiers[1].ID}); err != nil {
		t.Fatal(err)
	}
	created, err := s.CreateQualityProfile(ctx, profile)
	if err != nil {
		t.Fatalf("CreateQualityProfile() error = %v", err)
	}
	read, err := s.QualityProfile(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if read.FormatScoreCutoff != 2800 || read.MinFormatScoreGain != 50 ||
		!reflect.DeepEqual(read.ForbiddenFormats, []int64{tiers[1].ID}) || !reflect.DeepEqual(read.FormatScores, map[int64]int{tiers[0].ID: 800}) {
		t.Errorf("QualityProfile() = %+v; want the thresholds, the score and the forbidden tier", read)
	}

	// Saving again keeps the tier that is named, with its score, makes the
	// new one and removes the one left out.
	kept := size("Light", "0-4")
	kept.ID = tiers[0].ID
	_, changed, err := s.SaveFormatLadder(ctx, core.FormatLadder{ID: ladder.ID, Name: "Size of a film"},
		[]core.CustomFormat{kept, size("Medium", "4-")})
	if err != nil {
		t.Fatalf("SaveFormatLadder(existing) error = %v", err)
	}
	if changed[0].ID != tiers[0].ID || changed[1].ID == tiers[1].ID || changed[1].LadderName != "Size of a film" {
		t.Errorf("SaveFormatLadder(existing) tiers = %+v", changed)
	}
	read, err = s.QualityProfile(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(read.FormatScores, map[int64]int{tiers[0].ID: 800}) || len(read.ForbiddenFormats) != 0 {
		t.Errorf("after the ladder changed, scores = %v and forbidden = %v; want the kept score alone", read.FormatScores, read.ForbiddenFormats)
	}

	// A tier is not a format on its own: it is neither changed nor removed
	// as one.
	if err := s.DeleteCustomFormat(ctx, changed[0].ID); !errors.Is(err, core.ErrCustomFormatNotFound) {
		t.Errorf("DeleteCustomFormat(tier) error = %v, want %v", err, core.ErrCustomFormatNotFound)
	}
	if _, _, err := s.SaveFormatLadder(ctx, core.FormatLadder{Name: "size of a FILM"}, []core.CustomFormat{size("Other", "0-")}); !errors.Is(err, core.ErrFormatLadderExists) {
		t.Errorf("SaveFormatLadder(taken name) error = %v, want %v", err, core.ErrFormatLadderExists)
	}

	if err := s.DeleteFormatLadder(ctx, ladder.ID); err != nil {
		t.Fatalf("DeleteFormatLadder() error = %v", err)
	}
	if all, err = s.CustomFormats(ctx); err != nil || len(all) != 0 {
		t.Errorf("after the ladder is removed, CustomFormats() = %+v, %v; want none", all, err)
	}
	if err := s.DeleteFormatLadder(ctx, ladder.ID); !errors.Is(err, core.ErrFormatLadderNotFound) {
		t.Errorf("DeleteFormatLadder(unknown) error = %v, want %v", err, core.ErrFormatLadderNotFound)
	}
}
