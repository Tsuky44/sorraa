// Package ffprobe reads the audio and subtitle tracks of a media file with
// the ffprobe program. Without the program, it reports ErrUnavailable and
// the caller falls back on the name of the release.
package ffprobe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// ErrUnavailable reports that the ffprobe program cannot be run.
var ErrUnavailable = errors.New("ffprobe is not available")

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
		"-v", "error", "-print_format", "json", "-show_entries", "stream=codec_type:stream_tags=language",
		"--", filepath.Join(root, filepath.FromSlash(relative)))
	command.Stdout, command.Stderr = &out, &stderr
	if err := command.Run(); err != nil {
		return core.Tracks{}, fmt.Errorf("ffprobe %s: %w: %s", relative, err, bytes.TrimSpace(stderr.Bytes()))
	}

	return Parse(out.Bytes())
}

// Parse reads the JSON ffprobe prints: the languages of the audio and
// subtitle streams, as ISO 639-1 codes, each once. A stream whose language
// is not told is left out.
func Parse(output []byte) (core.Tracks, error) {
	var probed struct {
		Streams []struct {
			CodecType string            `json:"codec_type"`
			Tags      map[string]string `json:"tags"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(output, &probed); err != nil {
		return core.Tracks{}, fmt.Errorf("read ffprobe output: %w", err)
	}

	var tracks core.Tracks
	for _, stream := range probed.Streams {
		language, found := core.LanguageFromTag(stream.Tags["language"])
		if !found {
			continue
		}
		switch stream.CodecType {
		case "audio":
			if !slices.Contains(tracks.Audio, language) {
				tracks.Audio = append(tracks.Audio, language)
			}
		case "subtitle":
			if !slices.Contains(tracks.Subtitles, language) {
				tracks.Subtitles = append(tracks.Subtitles, language)
			}
		}
	}

	return tracks, nil
}
