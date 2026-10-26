package parser_test

import (
	"slices"
	"testing"

	"github.com/Tsuky44/sorraa/internal/parser"
)

func TestLanguageMarkers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		audio     []string
		subtitles []string
	}{
		{"Movie.2020.1080p.BluRay.x264.VF-GRP", []string{"fr"}, nil},
		{"Movie.2020.1080p.BluRay.x264.VFF-GRP", []string{"fr"}, nil},
		{"Movie.2020.1080p.BluRay.x264.VFQ-GRP", []string{"fr"}, nil},
		{"Movie.2020.1080p.BluRay.x264.VFI-GRP", []string{"fr"}, nil},
		{"Movie.2020.1080p.BluRay.x264.VOF-GRP", []string{"fr"}, nil},
		{"Movie.2020.TRUEFRENCH.1080p.BluRay.x264-GRP", []string{"fr"}, nil},
		{"Movie.2020.FRENCH.1080p.BluRay.x264-GRP", []string{"fr"}, nil},
		{"Movie.2020.MULTi.1080p.BluRay.x264-GRP", []string{"multi"}, nil},
		{"Movie.2020.MULTi.VFF.1080p.BluRay.x264-GRP", []string{"fr", "multi"}, nil},
		{"Movie.2020.VOSTFR.1080p.BluRay.x264-GRP", nil, []string{"fr"}},
		{"Movie.2020.SUBFRENCH.1080p.BluRay.x264-GRP", nil, []string{"fr"}},
		{"Movie.2020.SUB.FRENCH.1080p.BluRay.x264-GRP", nil, []string{"fr"}},
		{"Show.S01E02.VOSTFR.1080p.WEB.x264-GRP", nil, []string{"fr"}},
		{"Movie.2020.1080p.BluRay.x264-GRP", nil, nil},
		// Several subtitle languages say nothing of the audio.
		{"Show.S01E02.Multi-Subs.1080p.WEB.x264-GRP", nil, nil},
		{"Show.S01E02.MULTi.SUBS.1080p.WEB.x264-GRP", nil, nil},
		{"Show.S01E02.MULTi.VFF.Multi-Subs.1080p.WEB.x264-GRP", []string{"fr", "multi"}, nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			release := parser.Parse(test.name)
			if !slices.Equal(release.Languages, test.audio) {
				t.Errorf("audio languages = %v, want %v", release.Languages, test.audio)
			}
			if !slices.Equal(release.SubtitleLanguages, test.subtitles) {
				t.Errorf("subtitle languages = %v, want %v", release.SubtitleLanguages, test.subtitles)
			}
		})
	}
}
