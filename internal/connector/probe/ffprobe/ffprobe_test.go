package ffprobe_test

import (
	"context"
	"errors"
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
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse() = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
	if _, err := ffprobe.Parse([]byte("not json")); err == nil {
		t.Error("Parse(not json) error = nil")
	}
}

func TestProbeWithoutTheProgram(t *testing.T) {
	t.Parallel()

	_, err := ffprobe.New("sorraa-no-such-ffprobe").Probe(context.Background(), t.TempDir(), "a.mkv")
	if !errors.Is(err, ffprobe.ErrUnavailable) {
		t.Errorf("Probe() error = %v; want ErrUnavailable", err)
	}
}
