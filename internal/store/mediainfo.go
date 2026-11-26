package store

import (
	"encoding/json"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/core"
)

// What a probe read in a file (ADR 0046), as JSON. The shape is the
// store's own, so that a change of the domain type does not invalidate
// what is stored: a field added later reads as its zero.

type mediaInfoJSON struct {
	V               int                  `json:"v"`
	DurationSeconds int                  `json:"durationSeconds,omitempty"`
	BitRate         int64                `json:"bitRate,omitempty"`
	Video           *videoStreamJSON     `json:"video,omitempty"`
	Audio           []audioStreamJSON    `json:"audio"`
	Subtitles       []subtitleStreamJSON `json:"subtitles"`
}

type videoStreamJSON struct {
	Codec    string   `json:"codec"`
	Width    int      `json:"width"`
	Height   int      `json:"height"`
	BitDepth int      `json:"bitDepth,omitempty"`
	HDR      []string `json:"hdr,omitempty"`
}

type audioStreamJSON struct {
	Codec    string `json:"codec"`
	Channels int    `json:"channels"`
	Layout   string `json:"layout,omitempty"`
	Language string `json:"language,omitempty"`
	Default  bool   `json:"default,omitempty"`
}

type subtitleStreamJSON struct {
	Codec    string `json:"codec"`
	Language string `json:"language,omitempty"`
	Forced   bool   `json:"forced,omitempty"`
}

// encodeMediaInfo writes what a probe read; empty for a file never probed.
func encodeMediaInfo(info core.MediaInfo) (string, error) {
	if info.Version == 0 {
		return "", nil
	}
	out := mediaInfoJSON{
		V: info.Version, DurationSeconds: info.DurationSeconds, BitRate: info.BitRate,
		Audio: make([]audioStreamJSON, 0, len(info.Audio)), Subtitles: make([]subtitleStreamJSON, 0, len(info.Subtitles)),
	}
	if info.Video != nil {
		out.Video = &videoStreamJSON{
			Codec: info.Video.Codec, Width: info.Video.Width, Height: info.Video.Height, BitDepth: info.Video.BitDepth, HDR: info.Video.HDR,
		}
	}
	for _, audio := range info.Audio {
		out.Audio = append(out.Audio, audioStreamJSON(audio))
	}
	for _, subtitle := range info.Subtitles {
		out.Subtitles = append(out.Subtitles, subtitleStreamJSON(subtitle))
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return "", fmt.Errorf("encode media info: %w", err)
	}

	return string(encoded), nil
}

// decodeMediaInfo reads what a probe read. What cannot be read is a file
// never probed: the next probe of the library reads it again.
func decodeMediaInfo(stored string) core.MediaInfo {
	if stored == "" {
		return core.MediaInfo{}
	}
	var in mediaInfoJSON
	if err := json.Unmarshal([]byte(stored), &in); err != nil {
		return core.MediaInfo{}
	}
	info := core.MediaInfo{
		Version: in.V, DurationSeconds: in.DurationSeconds, BitRate: in.BitRate,
		Audio: make([]core.AudioStream, 0, len(in.Audio)), Subtitles: make([]core.SubtitleStream, 0, len(in.Subtitles)),
	}
	if in.Video != nil {
		hdr := in.Video.HDR
		if hdr == nil {
			hdr = []string{}
		}
		info.Video = &core.VideoStream{Codec: in.Video.Codec, Width: in.Video.Width, Height: in.Video.Height, BitDepth: in.Video.BitDepth, HDR: hdr}
	}
	for _, audio := range in.Audio {
		info.Audio = append(info.Audio, core.AudioStream(audio))
	}
	for _, subtitle := range in.Subtitles {
		info.Subtitles = append(info.Subtitles, core.SubtitleStream(subtitle))
	}

	return info
}
