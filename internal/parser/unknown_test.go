package parser_test

import (
	"slices"
	"testing"

	"github.com/Tsuky44/sorraa/internal/parser"
)

func TestUnknownWordsOfAName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		want []string
	}{
		{"The.Matrix.1999.1080p.BluRay.x264-GRP", nil},
		{"Breaking.Bad.S01E01.Pilot.1080p.WEB-DL.DDP5.1.H.264-NTb", nil},
		{"Movie.2010.1080p.BluRay.DTS-HD.MA.5.1.x264-GRP", nil},
		{"Movie.2010.1080p.AMZN.WEB-DL.DDP5.1.Atmos.H.264-GRP", nil},
		{"Movie.2010.FRENCH.1080p.WEB.H264-GRP", nil},
		{"Movie 2010 1080p WEB-DL 10bit HEVC-GRP", nil},
		{"Movie.2010.2160p.UHD.BluRay.REMUX.HDR.DV.HEVC.TrueHD.7.1.Atmos-GRP", nil},
		{"Movie.2010.1080p.BluRay.x264-GRP[rarbg]", nil},
		{"Movie.2010.REPACK.PROPER.EXTENDED.1080p.BluRay.x264-GRP", nil},
		{"A name without any technical word", nil},
		{"[SubsPlease] Sousou no Frieren - 28 (1080p) [ABCD1234].mkv", nil},
		{"The Matrix (1999) [1080p] [BluRay] [5.1] [YTS.MX]", nil},
		{"Movie.2010.1080p.BluRay.FOOBAR.x264-GRP", []string{"FOOBAR"}},
		{"Movie.2010.1080p.WEB-DL.ZZZ.QQQ.x264-GRP", []string{"ZZZ", "QQQ"}},
		{"Show.S02E03.1080p.WEB-DL.Mystery.H.264-GRP", []string{"Mystery"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := parser.Parse(tt.name).Unknown; !slices.Equal(got, tt.want) {
				t.Errorf("Parse(%q).Unknown = %q, want %q", tt.name, got, tt.want)
			}
		})
	}
}
