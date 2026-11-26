package core

// MediaInfoVersion is the version of what a probe reads in a file (ADR
// 0044). A file probed with an older version is probed again.
const MediaInfoVersion = 1

// MediaInfo is what a probe read in a media file: its streams and its
// length. The zero value is a file never probed.
type MediaInfo struct {
	// Version is the MediaInfoVersion the file was probed with; 0 when it
	// never was.
	Version int
	// DurationSeconds is the length of the file, 0 when not told.
	DurationSeconds int
	// BitRate is the overall bit rate in bits per second, 0 when not told.
	BitRate int64
	// Video is the main video stream; nil when the file has none.
	Video     *VideoStream
	Audio     []AudioStream
	Subtitles []SubtitleStream
}

// Probed tells that the file was probed with the current version.
func (m MediaInfo) Probed() bool {
	return m.Version >= MediaInfoVersion
}

// VideoStream is the main video stream of a file.
type VideoStream struct {
	// Codec is the codec as the probe names it (hevc, h264, av1).
	Codec  string
	Width  int
	Height int
	// BitDepth is the number of bits per colour, 0 when not told.
	BitDepth int
	// HDR lists the formats the stream header tells, among HDRDolbyVision,
	// HDR10 and HDRHLG; empty for SDR.
	HDR []string
}

// The HDR formats a stream header tells. HDR10+ lives in the frames, not
// the header: a probe does not tell it.
const (
	HDRDolbyVision = "dv"
	HDR10          = "hdr10"
	HDRHLG         = "hlg"
)

// AudioStream is one audio track of a file.
type AudioStream struct {
	// Codec is the codec as the probe names it (eac3, aac, truehd).
	Codec    string
	Channels int
	// Layout is the channel layout ("5.1(side)"), empty when not told.
	Layout string
	// Language is the ISO 639-1 code of the track, empty when not told.
	Language string
	Default  bool
}

// SubtitleStream is one subtitle track of a file.
type SubtitleStream struct {
	// Codec is the codec as the probe names it (subrip, ass,
	// hdmv_pgs_subtitle).
	Codec string
	// Language is the ISO 639-1 code of the track, empty when not told.
	Language string
	Forced   bool
}
