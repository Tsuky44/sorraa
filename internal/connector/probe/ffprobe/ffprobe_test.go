package ffprobe_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/connector/probe/ffprobe"
	"github.com/Tsuky44/sorraa/internal/core"
)

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		output string
		want   core.Tracks
	}{
		{
			name: "a VOSTFR file",
			output: `{"streams":[{"codec_type":"video"},{"codec_type":"audio","tags":{"language":"jpn"}},
				{"codec_type":"subtitle","tags":{"language":"fre"}},{"codec_type":"subtitle","tags":{"language":"eng"}}]}`,
			want: core.Tracks{Audio: []string{"ja"}, Subtitles: []string{"fr", "en"}},
		},
		{
			name: "a MULTi file with its French track",
			output: `{"streams":[{"codec_type":"audio","tags":{"language":"eng"}},{"codec_type":"audio","tags":{"language":"fra"}},
				{"codec_type":"audio","tags":{"language":"fra"}}]}`,
			want: core.Tracks{Audio: []string{"en", "fr"}},
		},
		{
			name:   "tracks that tell no language",
			output: `{"streams":[{"codec_type":"audio","tags":{"language":"und"}},{"codec_type":"audio"}]}`,
			want:   core.Tracks{},
		},
		{name: "no stream", output: `{}`, want: core.Tracks{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ffprobe.Parse([]byte(tt.output))
			if err != nil || !reflect.DeepEqual(got.Audio, tt.want.Audio) || !reflect.DeepEqual(got.Subtitles, tt.want.Subtitles) {
				t.Errorf("Parse() = %+v, %v; want %+v", got, err, tt.want)
			}
			if !got.Media.Probed() {
				t.Errorf("Parse() media = %+v; want it marked probed", got.Media)
			}
		})
	}
	if _, err := ffprobe.Parse([]byte("not json")); err == nil {
		t.Error("Parse(not json) error = nil")
	}
}

func TestParseReadsTheStreams(t *testing.T) {
	t.Parallel()

	output, err := os.ReadFile("testdata/hevc-dv-two-audio.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ffprobe.Parse(output)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	want := core.MediaInfo{
		Version:         core.MediaInfoVersion,
		DurationSeconds: 3730,
		BitRate:         15881813,
		// The cover art, a picture stored as a stream, is not the video.
		Video: &core.VideoStream{Codec: "hevc", Width: 3840, Height: 2160, BitDepth: 10, HDR: []string{core.HDRDolbyVision, core.HDR10}},
		Audio: []core.AudioStream{
			{Codec: "eac3", Channels: 6, Layout: "5.1(side)", Language: "fr", Default: true},
			{Codec: "eac3", Channels: 6, Layout: "5.1(side)", Language: "en"},
		},
		Subtitles: []core.SubtitleStream{
			{Codec: "subrip", Language: "fr", Forced: true},
			{Codec: "hdmv_pgs_subtitle", Language: "en"},
		},
	}
	if !reflect.DeepEqual(got.Media, want) {
		t.Errorf("Parse() media =\n%+v\nwant\n%+v", got.Media, want)
	}
	if !reflect.DeepEqual(got.Audio, []string{"fr", "en"}) || !reflect.DeepEqual(got.Subtitles, []string{"fr", "en"}) {
		t.Errorf("Parse() languages = %v, %v; want fr, en for both", got.Audio, got.Subtitles)
	}
}

func TestParseTellsHDRAndDepth(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		stream string
		want   core.VideoStream
	}{
		{
			name:   "an 8-bit SDR encode",
			stream: `{"codec_type":"video","codec_name":"h264","width":1920,"height":1080,"pix_fmt":"yuv420p"}`,
			want:   core.VideoStream{Codec: "h264", Width: 1920, Height: 1080, BitDepth: 8, HDR: []string{}},
		},
		{
			name:   "an HLG broadcast",
			stream: `{"codec_type":"video","codec_name":"hevc","width":3840,"height":2160,"pix_fmt":"yuv420p10le","color_transfer":"arib-std-b67"}`,
			want:   core.VideoStream{Codec: "hevc", Width: 3840, Height: 2160, BitDepth: 10, HDR: []string{core.HDRHLG}},
		},
		{
			name:   "a depth told outright",
			stream: `{"codec_type":"video","codec_name":"av1","width":1920,"height":800,"pix_fmt":"gbrp","bits_per_raw_sample":"12"}`,
			want:   core.VideoStream{Codec: "av1", Width: 1920, Height: 800, BitDepth: 12, HDR: []string{}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ffprobe.Parse([]byte(`{"streams":[` + tt.stream + `]}`))
			if err != nil || got.Media.Video == nil || !reflect.DeepEqual(*got.Media.Video, tt.want) {
				t.Errorf("Parse() video = %+v, %v; want %+v", got.Media.Video, err, tt.want)
			}
		})
	}
}

func TestProbeWithoutTheProgram(t *testing.T) {
	t.Parallel()

	_, err := ffprobe.New("sorraa-no-such-ffprobe").Probe(context.Background(), t.TempDir(), "a.mkv")
	if !errors.Is(err, ffprobe.ErrUnavailable) || !errors.Is(err, core.ErrProbeUnavailable) {
		t.Errorf("Probe() error = %v; want ErrUnavailable, a core.ErrProbeUnavailable", err)
	}
}
