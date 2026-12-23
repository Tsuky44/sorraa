package parser

// Source is where the video of a release was taken from.
type Source string

// The sources a release name can state, worst first.
const (
	SourceCam      Source = "cam"
	SourceTelesync Source = "telesync"
	SourceTelecine Source = "telecine"
	SourceScreener Source = "screener"
	SourceDVD      Source = "dvd"
	SourceTV       Source = "tv"
	SourceWebRip   Source = "webrip"
	SourceWebDL    Source = "webdl"
	SourceBluray   Source = "bluray"
)

// VideoCodec is how the video of a release is encoded.
type VideoCodec string

// The video codecs a release name can state.
const (
	VideoH264  VideoCodec = "h264"
	VideoH265  VideoCodec = "h265"
	VideoAV1   VideoCodec = "av1"
	VideoVP9   VideoCodec = "vp9"
	VideoXviD  VideoCodec = "xvid"
	VideoMPEG2 VideoCodec = "mpeg2"
	VideoVC1   VideoCodec = "vc1"
)

// AudioCodec is how the main audio track of a release is encoded.
type AudioCodec string

// The audio codecs a release name can state.
const (
	AudioTrueHD AudioCodec = "truehd"
	AudioDTSX   AudioCodec = "dts-x"
	AudioDTSHD  AudioCodec = "dts-hd"
	AudioDTS    AudioCodec = "dts"
	AudioEAC3   AudioCodec = "eac3"
	AudioAC3    AudioCodec = "ac3"
	AudioAAC    AudioCodec = "aac"
	AudioFLAC   AudioCodec = "flac"
	AudioOpus   AudioCodec = "opus"
	AudioMP3    AudioCodec = "mp3"
	AudioPCM    AudioCodec = "pcm"
)

// HDRFormat is a high dynamic range format of a release.
type HDRFormat string

// The HDR formats a release name can state.
const (
	HDRDolbyVision HDRFormat = "dv"
	HDR10          HDRFormat = "hdr10"
	HDR10Plus      HDRFormat = "hdr10plus"
	HDRHLG         HDRFormat = "hlg"
)

// LanguageMulti stands, among the languages of a release, for several audio
// tracks whose languages the name does not list.
const LanguageMulti = "multi"

// LanguageOriginal stands, among the languages of a release, for the
// original language of the title, which the name does not say: German DL
// is German and the original.
const LanguageOriginal = "original"

// Release is what the name of a release says. A field the name is silent
// about is left empty: nothing is guessed.
type Release struct {
	// Title is the title of the film or of the series, as the name writes
	// it, separators turned into spaces.
	Title string
	// Year is the year next to the title, or 0.
	Year int
	// Seasons lists the seasons the release covers, in order; empty when
	// the name gives none, as for a film.
	Seasons []int
	// Episodes lists the episodes covered in the one season of Seasons;
	// empty for whole seasons.
	Episodes []int
	// Absolute lists the episodes the name numbers without a season: as
	// anime releases do, counted from the first of the series ("Title -
	// 28"), or as the files of a season pack do ("Title.E05"). Empty when
	// the name gives none.
	Absolute []int
	// Leading is a number opening a name that says nothing else of an
	// episode ("01 - Pilot", "12"), or 0. Only a season known from
	// elsewhere makes it an episode: alone, it may be a title ("300").
	Leading int
	// Counted is a number of three or four digits opening a name that gives
	// its season and episode as well, or 0: the episode counted from the
	// first of the series ("0892 One Piece S21E001"), or a word of the title
	// ("911 Lone Star S01E01"), in which it stays.
	Counted int

	Source Source
	// Remux tells an untouched copy of the disc's video.
	Remux bool
	// Light tells a small re-encode of a disc, as French trackers name
	// them (HDLight, 4KLight, mHD): a Bluray source, of less weight and
	// less detail than an ordinary encode.
	Light bool
	// Resolution is the number of lines (720, 1080, 2160…), or 0.
	Resolution int

	VideoCodec VideoCodec
	AudioCodec AudioCodec
	// AudioChannels is the layout as written, "5.1" for instance.
	AudioChannels string
	Atmos         bool
	// HDR lists the formats stated, in alphabetical order.
	HDR []HDRFormat
	// Languages lists the audio languages stated, by name (FRENCH, VFF) or
	// in a list in brackets ([FR+EN]), as ISO 639-1 codes, LanguageMulti and
	// LanguageOriginal, in alphabetical order.
	Languages []string
	// SubtitleLanguages lists the languages of the subtitles stated
	// (VOSTFR, SUBFRENCH), as ISO 639-1 codes, in alphabetical order. They
	// say nothing of the audio.
	SubtitleLanguages []string

	// StreamingService is the service a web release was taken from, in
	// lower case ("amzn", "nf", "dsnp"…), read only where names put it:
	// right before WEB. Empty when the name does not say.
	StreamingService string
	// BitDepth is the bits per colour the name states (10), or 0.
	BitDepth int
	// FrenchVariant is the French dub the name states: "vff" (France,
	// TRUEFRENCH too), "vfq" (Quebec), "vfi" (international), "vf2" (France
	// and Quebec). The language stays "fr" in Languages.
	FrenchVariant string

	// Edition is the cut of a film ("extended", "director's cut"…).
	Edition string
	Proper  bool
	Repack  bool
	// Revision is 1 for a first release, and one more for each proper or
	// repack that replaces it.
	Revision int
	// Group is the release group that signed the name.
	Group string
	// Unknown lists, as written, the words among the technical ones that
	// nothing recognised: a name with some is read with less confidence.
	Unknown []string
}
