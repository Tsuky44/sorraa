// Package ffprobe reads the streams of a media file with the ffprobe
// program: its video, its audio and subtitle tracks and their languages,
// its length (ADR 0026, ADR 0044). Without the program, it reports
// ErrUnavailable and the caller falls back on the name of the release.
package ffprobe

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// ErrUnavailable reports that the ffprobe program cannot be run.
var ErrUnavailable = fmt.Errorf("ffprobe is not available: %w", core.ErrProbeUnavailable)

// timeout bounds the reading of one file.
const timeout = 30 * time.Second

// Prober runs ffprobe.
type Prober struct {
	// binary is the program to run; "ffprobe" is looked up in the PATH.
	binary string
}

// New returns a prober running the given program, or ffprobe from the PATH
// when binary is empty.
func New(binary string) *Prober {
	if binary == "" {
		binary = "ffprobe"
	}

	return &Prober{binary: binary}
}

// Probe returns the tracks of the file at relative, from the folder root.
func (p *Prober) Probe(ctx context.Context, root, relative string) (core.Tracks, error) {
	program, err := exec.LookPath(p.binary)
	if err != nil {
		return core.Tracks{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var out, stderr bytes.Buffer
	command := exec.CommandContext(ctx, program, //nolint:gosec // the program is the configured one, the file a path of the library
		"-v", "error", "-print_format", "json", "-show_format", "-show_streams",
		"--", filepath.Join(root, filepath.FromSlash(relative)))
	command.Stdout, command.Stderr = &out, &stderr
	if err := command.Run(); err != nil {
		return core.Tracks{}, fmt.Errorf("ffprobe %s: %w: %s", relative, err, bytes.TrimSpace(stderr.Bytes()))
	}

	return Parse(out.Bytes())
}

// stream is one stream of the JSON ffprobe prints, with what is read of it.
type stream struct {
	CodecType        string            `json:"codec_type"`
	CodecName        string            `json:"codec_name"`
	Width            int               `json:"width"`
	Height           int               `json:"height"`
	PixelFormat      string            `json:"pix_fmt"`
	BitsPerRawSample string            `json:"bits_per_raw_sample"`
	ColorTransfer    string            `json:"color_transfer"`
	Channels         int               `json:"channels"`
	ChannelLayout    string            `json:"channel_layout"`
	Disposition      map[string]int    `json:"disposition"`
	Tags             map[string]string `json:"tags"`
	SideData         []struct {
		Type string `json:"side_data_type"`
	} `json:"side_data_list"`
}

// Parse reads the JSON ffprobe prints: the languages of the audio and
// subtitle streams, as ISO 639-1 codes, each once, and everything else the
// streams and the container tell. A stream whose language is not told
// counts without one.
func Parse(output []byte) (core.Tracks, error) {
	var probed struct {
		Streams []stream `json:"streams"`
		Format  struct {
			Duration string `json:"duration"`
			BitRate  string `json:"bit_rate"`
		} `json:"format"`
	}
	if err := json.Unmarshal(output, &probed); err != nil {
		return core.Tracks{}, fmt.Errorf("read ffprobe output: %w", err)
	}

	tracks := core.Tracks{Media: core.MediaInfo{
		Version:   core.MediaInfoVersion,
		Audio:     []core.AudioStream{},
		Subtitles: []core.SubtitleStream{},
	}}
	if seconds, err := strconv.ParseFloat(probed.Format.Duration, 64); err == nil && seconds > 0 {
		tracks.Media.DurationSeconds = int(math.Round(seconds))
	}
	if rate, err := strconv.ParseInt(probed.Format.BitRate, 10, 64); err == nil && rate > 0 {
		tracks.Media.BitRate = rate
	}
	for _, s := range probed.Streams {
		language, known := core.LanguageFromTag(s.Tags["language"])
		switch s.CodecType {
		case "video":
			// Cover art is a picture stored as a video stream.
			if tracks.Media.Video == nil && s.Disposition["attached_pic"] == 0 {
				tracks.Media.Video = video(s)
			}
		case "audio":
			tracks.Media.Audio = append(tracks.Media.Audio, core.AudioStream{
				Codec: s.CodecName, Channels: s.Channels, Layout: s.ChannelLayout, Language: language, Default: s.Disposition["default"] == 1,
			})
			if known && !slices.Contains(tracks.Audio, language) {
				tracks.Audio = append(tracks.Audio, language)
			}
		case "subtitle":
			tracks.Media.Subtitles = append(tracks.Media.Subtitles, core.SubtitleStream{
				Codec: s.CodecName, Language: language, Forced: s.Disposition["forced"] == 1,
			})
			if known && !slices.Contains(tracks.Subtitles, language) {
				tracks.Subtitles = append(tracks.Subtitles, language)
			}
		}
	}

	return tracks, nil
}

// video reads a video stream: its size, its depth and the HDR formats its
// header tells.
func video(s stream) *core.VideoStream {
	out := &core.VideoStream{Codec: s.CodecName, Width: s.Width, Height: s.Height, BitDepth: bitDepth(s), HDR: []string{}}
	for _, side := range s.SideData {
		if strings.Contains(strings.ToLower(side.Type), "dovi") {
			out.HDR = append(out.HDR, core.HDRDolbyVision)

			break
		}
	}
	switch s.ColorTransfer {
	case "smpte2084":
		out.HDR = append(out.HDR, core.HDR10)
	case "arib-std-b67":
		out.HDR = append(out.HDR, core.HDRHLG)
	}

	return out
}

// bitDepth reads the bits per colour of a video stream: as told, else from
// its pixel format (yuv420p10le is 10 bits, yuv420p is 8); 0 when neither
// says.
func bitDepth(s stream) int {
	if bits, err := strconv.Atoi(s.BitsPerRawSample); err == nil && bits > 0 {
		return bits
	}
	format := s.PixelFormat
	for _, bits := range []int{16, 14, 12, 10, 9} {
		if strings.Contains(format, "p"+strconv.Itoa(bits)) {
			return bits
		}
	}
	if strings.HasPrefix(format, "yuv") || strings.HasPrefix(format, "nv12") {
		return 8
	}

	return 0
}
