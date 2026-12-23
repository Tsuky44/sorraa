package core

import "time"

// NotificationSample is a made-up event and the message a person would read
// of it.
type NotificationSample struct {
	Event   DeliveredEvent
	Message NotificationMessage
}

// NotificationSamples are the messages a person would read for each tone of
// the legend, in its order (ADR 0053): what the legend of the colours shows
// as examples. They are written by NotificationOf, LiveNotification and
// NotificationTest from made-up events, so that an example reads as a real
// message does; the poster and the link are left to the caller, as for a
// real message.
func NotificationSamples(language string, at time.Time) []NotificationSample {
	const gb = int64(1) << 30
	film := DeliveredEvent{
		Event:      Event{MediaTitle: "Dune : Deuxième partie", At: at},
		MediaKind:  MediaKindMovie,
		TMDBID:     693134,
		Year:       2024,
		PosterPath: "/1pdfLvkbY9ohJlCjQH2CZjjYVvJ.jpg",
	}
	episode := DeliveredEvent{
		Event:      Event{MediaTitle: "The Last of Us", At: at},
		MediaKind:  MediaKindSeries,
		TMDBID:     100088,
		UnitKind:   UnitKindEpisode,
		UnitTitle:  "Le Chemin",
		Season:     2,
		Episode:    3,
		PosterPath: "/uKvVjHNqB5VmOrdxqAt2F7J78ED.jpg",
	}
	release := "Dune.Part.Two.2024.MULTi.VFF.2160p.WEB-DL.DV.HDR10.DDP5.1.Atmos.H265-SUPPLY"
	held := &HeldFile{Quality: QualityWebDL1080p, Languages: []string{"fr"}, FormatScore: 300}

	requested := episode
	requested.Kind, requested.UnitKind, requested.UnitTitle = EventRequested, "", ""
	requested.Message, requested.RequesterName = RequestMadeMessage(1), "Léa"

	grabbed := film
	grabbed.Kind, grabbed.GrabID, grabbed.ReleaseName = EventGrabbed, 1, release
	grabbed.Quality, grabbed.Size = QualityWebDL2160p, 18*gb+400<<20
	grabbed.Indexer, grabbed.DownloadClient = "ALPHA", "qBittorrent"
	grabbed.Choice = &Choice{
		Trigger: TriggerScheduled, Weighed: 14, Accepted: 6, Held: held,
		Gains: []UpgradeGain{GainQuality, GainFormatScore}, Decision: Decision{FormatScore: 1700},
	}

	taken := grabbed
	taken.Choice = &Choice{Trigger: TriggerScheduled, Weighed: 14, Accepted: 6, Decision: Decision{FormatScore: 1700}}

	downloading := LiveNotification(grabbed, LiveMessage{}, GrabProgress{
		Status: GrabDownloading, Progress: 0.42, Size: grabbed.Size, Left: grabbed.Size * 58 / 100, ETA: 18 * time.Minute,
	}, language)

	downloaded := DownloadedNotification(grabbed, GrabProgress{Size: grabbed.Size, Downloaded: at.Add(31 * time.Minute)}, language)

	started := grabbed
	started.Kind = EventImportStarted
	importing := LiveNotification(started, LiveMessage{Phase: LiveImport}, GrabProgress{Status: GrabCompleted, Run: &ImportRun{
		ImportProgress: ImportProgress{Files: 1, Bytes: grabbed.Size, BytesDone: grabbed.Size * 3 / 8},
		Step:           ImportCopying, Speed: 84 << 20, ETA: 2*time.Minute + 20*time.Second,
	}}, language)

	imported := episode
	imported.Kind, imported.ReleaseName = EventImported, "The.Last.of.Us.S02E03.MULTi.1080p.WEB.H264-FW"
	imported.Quality, imported.Size, imported.Indexer = QualityWebDL1080p, 2*gb+300<<20, "BRAVO"
	imported.Message = "/media/Series/The Last of Us/Season 02/The Last of Us - S02 E03 [FR+EN] WEBDL-1080p.mkv"

	available := episode
	available.Kind, available.UnitKind, available.UnitTitle = EventRequestChanged, "", ""
	available.Message, available.RequesterName = RequestChangeMessage(1, RequestAvailable), "Léa"

	upgraded := film
	upgraded.Kind, upgraded.ReleaseName = EventUpgraded, release
	upgraded.Quality, upgraded.Size, upgraded.Indexer = QualityWebDL2160p, grabbed.Size, "ALPHA"
	upgraded.Message = "/media/Films/Dune Deuxième partie (2024)/Dune Deuxième partie (2024) [FR+EN] - WEBDL-2160p.mkv"
	upgraded.Replacement = &Replacement{
		File: HeldFile{Quality: QualityWebDL2160p, FormatScore: 1700}, Replaced: held,
		Gains: []UpgradeGain{GainQuality, GainFormatScore},
	}

	failed := episode
	failed.Kind, failed.ReleaseName = EventDownloadFailed, "The.Last.of.Us.S02E03.VOSTFR.1080p.WEB.H264-NoTag"
	failed.Quality, failed.Indexer, failed.DownloadClient = QualityWebDL1080p, "ALPHA", "qBittorrent"
	failed.Message = ReasonNotListed.Say()
	failed.Failure = &FailureOutcome{Blocklisted: true, SearchedAgain: true}

	degraded := DeliveredEvent{Event: Event{
		Kind: EventHealthDegraded, At: at,
		Message: string(HealthDownloadClientUnreachable) + " (qBittorrent); " + string(HealthRootFolderLowSpace) + " (/media/Films)",
	}}
	restored := DeliveredEvent{Event: Event{Kind: EventHealthRestored, At: at}}

	renamed := episode
	renamed.Kind, renamed.UnitKind, renamed.UnitTitle, renamed.Message = EventRenamed, UnitKindSeason, "", "12 files"

	deleted := film
	deleted.Kind, deleted.Message = EventDeleted, DeletedFilesKept

	recovered := HealthRestoredNotification(restored, degraded.Message, at.Add(-15*time.Minute), language)

	samples := []NotificationSample{{Event: grabbed, Message: downloading}, {Event: grabbed, Message: downloaded}, {Event: started, Message: importing}}
	for _, event := range []DeliveredEvent{imported, available, upgraded, failed, degraded} {
		samples = append(samples, NotificationSample{Event: event, Message: NotificationOf(event, language)})
	}
	samples = append(samples, NotificationSample{Event: restored, Message: recovered})
	for _, event := range []DeliveredEvent{renamed, deleted} {
		samples = append(samples, NotificationSample{Event: event, Message: NotificationOf(event, language)})
	}
	test := NotificationTest("Discord", language, at)

	return append([]NotificationSample{
		{Event: requested, Message: NotificationOf(requested, language)},
		{Event: taken, Message: NotificationOf(taken, language)},
		{Event: grabbed, Message: NotificationOf(grabbed, language)},
	}, append(samples, NotificationSample{Event: DeliveredEvent{Event: Event{Kind: EventTest, At: at}}, Message: test})...)
}
