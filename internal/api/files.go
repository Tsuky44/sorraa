package api

import (
	"context"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// MediaFiles is the port to the files of a media in detail (ADR 0046).
type MediaFiles interface {
	Files(ctx context.Context, mediaID int64) (app.MediaFileDetails, error)
}

func (s *server) ListMediaFiles(ctx context.Context, request apigen.ListMediaFilesRequestObject) (apigen.ListMediaFilesResponseObject, error) {
	details, err := s.Files.Files(ctx, request.MediaId)
	if err != nil {
		return nil, err
	}

	out := apigen.ListMediaFiles200JSONResponse{
		Items: make([]apigen.MediaFileDetail, 0, len(details.Files)), Versions: make([]apigen.VersionTerms, 0, len(details.Versions)),
	}
	for _, version := range details.Versions {
		terms := apigen.VersionTerms{VersionId: version.VersionID}
		if version.Profile != nil {
			profile := toProfileTerms(*version.Profile)
			terms.Profile = &profile
		}
		out.Versions = append(out.Versions, terms)
	}
	for _, detail := range details.Files {
		out.Items = append(out.Items, toMediaFileDetail(detail))
	}

	return out, nil
}

func toMediaFileDetail(detail app.FileDetail) apigen.MediaFileDetail {
	file := detail.File
	out := apigen.MediaFileDetail{
		Id: file.ID, UnitId: file.UnitID, VersionId: file.VersionID, Path: file.Path, AbsolutePath: optional(file.AbsolutePath()), Size: file.Size,
		Quality: string(file.Quality), Revision: max(file.Revision, 1), Languages: nonNil(file.Languages),
		SubtitleLanguages: nonNil(file.SubtitleLanguages), TracksProbed: file.TracksProbed, FormatScore: file.FormatScore,
		ReleaseName: file.ReleaseName, ImportedAt: file.ImportedAt, Upgraded: detail.Upgraded,
		Name: toReleaseInfo(detail.Name), NameFrom: apigen.MediaFileDetailNameFromFile,
		Formats: toDecision(core.Decision{Formats: detail.Formats}).Formats, CurrentFormatScore: detail.CurrentFormatScore,
		BelowCutoff: detail.BelowCutoff,
	}
	if detail.NameFromRelease {
		out.NameFrom = apigen.MediaFileDetailNameFromRelease
	}
	if file.MediaInfo.Probed() {
		info := toMediaInfo(file.MediaInfo)
		out.MediaInfo = &info
	}

	return out
}

func toMediaInfo(info core.MediaInfo) apigen.MediaInfo {
	out := apigen.MediaInfo{
		Audio: make([]apigen.AudioStream, 0, len(info.Audio)), Subtitles: make([]apigen.SubtitleStream, 0, len(info.Subtitles)),
	}
	if info.DurationSeconds > 0 {
		out.DurationSeconds = &info.DurationSeconds
	}
	if info.BitRate > 0 {
		out.BitRate = &info.BitRate
	}
	if video := info.Video; video != nil {
		out.Video = &apigen.VideoStream{Codec: video.Codec, Width: video.Width, Height: video.Height, Hdr: nonNil(video.HDR)}
		if video.BitDepth > 0 {
			out.Video.BitDepth = &video.BitDepth
		}
	}
	for _, audio := range info.Audio {
		stream := apigen.AudioStream{Codec: audio.Codec, Channels: audio.Channels, Layout: optional(audio.Layout), Language: optional(audio.Language)}
		if audio.Default {
			stream.Default = &audio.Default
		}
		out.Audio = append(out.Audio, stream)
	}
	for _, subtitle := range info.Subtitles {
		out.Subtitles = append(out.Subtitles, apigen.SubtitleStream{Codec: subtitle.Codec, Forced: subtitle.Forced, Language: optional(subtitle.Language)})
	}

	return out
}

func toProfileTerms(terms core.ProfileTerms) apigen.ProfileTerms {
	out := apigen.ProfileTerms{
		Name: terms.Name, Cutoff: string(terms.Cutoff), UpgradesAllowed: terms.UpgradesAllowed,
		MinFormatScore: terms.MinFormatScore, MinFormatScoreGain: terms.MinFormatScoreGain,
	}
	if terms.FormatScoreCutoff > 0 {
		out.FormatScoreCutoff = &terms.FormatScoreCutoff
	}

	return out
}

// nonNil returns an empty list for none, as the contract asks for a list.
func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}

	return values
}
