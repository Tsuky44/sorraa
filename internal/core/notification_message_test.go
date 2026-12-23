package core_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// daredevilGrab is the grab of an episode that replaces a file held, as the
// history keeps it (ADR 0039, ADR 0053).
func daredevilGrab() core.DeliveredEvent {
	return core.DeliveredEvent{
		Event: core.Event{
			ID: 11215, MediaID: 452, Kind: core.EventGrabbed, MediaTitle: "Daredevil : Born Again", Quality: core.QualityWebDL2160p,
			ReleaseName: "Daredevil.Born.Again.S01E05.MULTi.HDR.2160p.WEB.H265-TFA.mkv", Indexer: "BRAVO", DownloadClient: "Qbittorrent",
			GrabID: 466, Size: 4324986318, At: time.Date(2026, 11, 27, 8, 59, 18, 0, time.UTC),
			Choice: &core.Choice{
				Trigger: core.TriggerScheduled, Weighed: 26, Accepted: 7,
				Decision: core.Decision{Accepted: true, Quality: core.QualityWebDL2160p, FormatScore: 2960, Formats: []core.FormatMatch{
					{ID: 2, Name: "2160p", Score: 1000, Ladder: "Resolution"},
					{ID: 3, Name: "MULTi", Score: 1000, Ladder: "French audio"},
					{ID: 17, Name: "x265 / HEVC", Score: 200},
					{ID: 19, Name: "HDR", Score: 0},
					{ID: 30, Name: "Episode 2-5 GB", Score: 760, Ladder: "Episode size"},
				}},
				Held:  &core.HeldFile{Quality: core.QualityWebRip2160p, FormatScore: 1000},
				Gains: []core.UpgradeGain{core.GainQuality, core.GainFormatScore},
			},
		},
		MediaKind: core.MediaKindSeries, TMDBID: 202555, UnitKind: core.UnitKindEpisode, Season: 1, Episode: 5, UnitTitle: "Dommages et intérêts",
	}
}

func TestNotificationOfTellsTheEvent(t *testing.T) {
	upgrade := core.DeliveredEvent{
		Event: core.Event{
			Kind: core.EventUpgraded, MediaTitle: "Dexter - Résurrection", Quality: core.QualityWebDL2160p,
			ReleaseName: "Dexter.Resurrection.S01E01.MULTi.HDR.2160p.WEB.x265-SUPPLY", Indexer: "The Old School (API)", Size: 5774796798,
			Message: "Dexter - Resurrection (2025)/Saison 01/Dexter - Résurrection - S01 E01 [FR] WEBDL-2160p.mkv",
			Replacement: &core.Replacement{
				File:     core.HeldFile{Quality: core.QualityWebDL2160p, FormatScore: 2220},
				Replaced: &core.HeldFile{Quality: core.QualityWebDL2160p, FormatScore: 1000},
				Gains:    []core.UpgradeGain{core.GainFormatScore},
			},
		},
		MediaKind: core.MediaKindSeries, UnitKind: core.UnitKindEpisode, Season: 1, Episode: 1,
	}

	cases := []struct {
		name     string
		event    core.DeliveredEvent
		language string
		want     core.NotificationMessage
	}{
		{
			name: "grab of an episode says why it was taken", event: daredevilGrab(), language: "fr",
			want: core.NotificationMessage{
				Tone: core.ToneGrab, Headline: "Amélioration proposée", Subject: "Daredevil : Born Again S01E05", Episode: "Dommages et intérêts",
				Release: "Daredevil.Born.Again.S01E05.MULTi.HDR.2160p.WEB.H265-TFA.mkv",
				Fields: []core.MessageField{
					{"Qualité", "WEBDL-2160p"},
					{"Score", "1000 → 2960 (+1960)"},
					{"Taille", "4,0 Go"},
					{"Indexeur", "BRAVO"},
					{"Client", "Qbittorrent"},
					{"Formats", "2160p +1000, MULTi +1000, Episode 2-5 GB +760, x265 / HEVC +200"},
					{"Pourquoi", "Recherche planifiée, 1re des 7 acceptées sur 26 pesées"},
					{"Remplace", "WEBRip-2160p"},
					{"Apporte", "une meilleure qualité, un meilleur score de formats"},
				},
			},
		},
		{
			name: "grab of a first file says its score and the formats behind it",
			event: core.DeliveredEvent{
				Event: core.Event{
					Kind: core.EventGrabbed, MediaTitle: "JoJo's Bizarre Adventure", Quality: core.QualityWebDL1080p,
					ReleaseName: "JoJos.Bizarre.Adventure.S05E11.MULTi.1080p.WEB.x265-SHOWTIMES", Indexer: "The Old School (API)", Size: 747634688,
					Choice: &core.Choice{
						Trigger: core.TriggerScheduled, Weighed: 7, Accepted: 1,
						Decision: core.Decision{Accepted: true, Quality: core.QualityWebDL1080p, FormatScore: 2500, Formats: []core.FormatMatch{
							{ID: 3, Name: "MULTi", Score: 1000},
							{ID: 21, Name: "Episode 0-2 GB", Score: 800},
							{ID: 2, Name: "1080p", Score: 500},
							{ID: 17, Name: "x265 / HEVC", Score: 200},
						}},
					},
				},
				MediaKind: core.MediaKindSeries, UnitKind: core.UnitKindEpisode, Season: 5, Episode: 11,
			},
			language: "fr",
			want: core.NotificationMessage{
				Tone: core.ToneGrab, Headline: "Release prise", Subject: "JoJo's Bizarre Adventure S05E11",
				Release: "JoJos.Bizarre.Adventure.S05E11.MULTi.1080p.WEB.x265-SHOWTIMES",
				Fields: []core.MessageField{
					{"Qualité", "WEBDL-1080p"},
					{"Score", "2500"},
					{"Taille", "713 Mo"},
					{"Indexeur", "The Old School (API)"},
					{"Formats", "MULTi +1000, Episode 0-2 GB +800, 1080p +500, x265 / HEVC +200"},
					{"Pourquoi", "Recherche planifiée, seule acceptée sur 7 pesées"},
				},
			},
		},
		{
			name: "upgrade says what it replaces and brings", event: upgrade, language: "en",
			want: core.NotificationMessage{
				Tone: core.ToneUpgrade, Headline: "Upgraded", Subject: "Dexter - Résurrection S01E01",
				Release: "Dexter.Resurrection.S01E01.MULTi.HDR.2160p.WEB.x265-SUPPLY",
				Fields: []core.MessageField{
					{"Quality", "WEBDL-2160p"},
					{"Score", "1000 → 2220 (+1220)"},
					{"Size", "5.4 GB"},
					{"Indexer", "The Old School (API)"},
					{"Replaces", "WEBDL-2160p"},
					{"Brings", "a better format score"},
					{"File", "Dexter - Résurrection - S01 E01 [FR] WEBDL-2160p.mkv"},
				},
			},
		},
		{
			name: "failure says why and what followed",
			event: core.DeliveredEvent{
				Event: core.Event{
					Kind: core.EventDownloadFailed, MediaTitle: "Divergente 2 : L'Insurrection", ReleaseName: "Divergente.2.2015.MULTI.VFF.1080p",
					Message: "marked as failed by the user", Indexer: "ALPHA", Size: 11551605916,
					Failure: &core.FailureOutcome{Blocklisted: true, SearchedAgain: true},
				},
				MediaKind: core.MediaKindMovie, Year: 2015,
			},
			language: "fr",
			want: core.NotificationMessage{
				Tone: core.ToneFailure, Headline: "Téléchargement échoué", Subject: "Divergente 2 : L'Insurrection (2015)",
				Release: "Divergente.2.2015.MULTI.VFF.1080p",
				Fields: []core.MessageField{
					{"Raison", "marquée en échec par l’utilisateur"},
					{"Suite", "mise en liste noire, une autre release est cherchée"},
					{"Taille", "11 Go"},
					{"Indexeur", "ALPHA"},
				},
			},
		},
		{
			name: "request made names who asked",
			event: core.DeliveredEvent{
				Event:     core.Event{Kind: core.EventRequested, MediaTitle: "Un bon avocat", Message: core.RequestMadeMessage(1)},
				MediaKind: core.MediaKindMovie, Year: 2026, RequesterName: "Alice",
			},
			language: "fr",
			want: core.NotificationMessage{
				Tone: core.ToneRequest, Headline: "Demandé", Subject: "Un bon avocat (2026)", Body: "Demandé par Alice. Une recherche est lancée.",
			},
		},
		{
			name: "request served is available",
			event: core.DeliveredEvent{
				Event:     core.Event{Kind: core.EventRequestChanged, MediaTitle: "Un bon avocat", Message: core.RequestChangeMessage(1, core.RequestAvailable)},
				MediaKind: core.MediaKindMovie, Year: 2026, RequesterName: "Alice",
			},
			language: "fr",
			want: core.NotificationMessage{
				Tone: core.ToneAvailable, Headline: "Disponible", Subject: "Un bon avocat (2026)",
				Body: "La demande de Alice est satisfaite : tout ce qui a été demandé est dans la bibliothèque.",
			},
		},
		{
			name: "rename of several files",
			event: core.DeliveredEvent{
				Event: core.Event{Kind: core.EventRenamed, MediaTitle: "Lost", Message: "12 files"}, MediaKind: core.MediaKindSeries,
			},
			language: "fr",
			want:     core.NotificationMessage{Tone: core.ToneRename, Headline: "Renommé", Subject: "Lost", Body: "12 fichiers renommés"},
		},
		{
			name: "removal of a season with its files",
			event: core.DeliveredEvent{
				Event:     core.Event{Kind: core.EventDeleted, MediaTitle: "Lost", Message: core.DeletedWithFiles},
				MediaKind: core.MediaKindSeries, UnitKind: core.UnitKindSeason, Season: 2,
			},
			language: "en",
			want: core.NotificationMessage{
				Tone: core.ToneDelete, Headline: "Deleted", Subject: "Lost, season 2", Body: "Taken out of the library.",
				Fields: []core.MessageField{{"Files", "deleted"}},
			},
		},
		{
			name: "health problems in words, about no media",
			event: core.DeliveredEvent{Event: core.Event{
				Kind: core.EventHealthDegraded, Message: "root_folder_low_space (/media/Films); indexer_failing (ALPHA); something_new",
			}},
			language: "xx",
			want: core.NotificationMessage{
				Tone: core.ToneHealthProblem, Headline: "Problème de santé",
				Body: "Un dossier racine est presque plein : /media/Films\nUn indexeur est en échec : ALPHA\nsomething_new",
			},
		},
		{
			name:     "health restored has its own tone",
			event:    core.DeliveredEvent{Event: core.Event{Kind: core.EventHealthRestored}},
			language: "en",
			want:     core.NotificationMessage{Tone: core.ToneHealthRestored, Headline: "Health restored", Body: "Everything works again."},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := core.NotificationOf(tc.event, tc.language)
			if got.Tone != tc.want.Tone || got.Headline != tc.want.Headline || got.Subject != tc.want.Subject || got.Episode != tc.want.Episode ||
				got.Release != tc.want.Release || got.Body != tc.want.Body || !slices.Equal(got.Fields, tc.want.Fields) {
				t.Fatalf("message = %+v\nwant %+v", got, tc.want)
			}
		})
	}

	message := core.NotificationOf(daredevilGrab(), "fr")
	if got := message.Title(); got != "Amélioration proposée · Daredevil : Born Again S01E05" {
		t.Fatalf("title = %q", got)
	}
	text := message.Text()
	if !strings.HasPrefix(text, "Amélioration proposée · Daredevil : Born Again S01E05\nDommages et intérêts\nDaredevil.Born") ||
		!strings.Contains(text, "\nQualité : WEBDL-2160p\n") {
		t.Fatalf("text = %q", text)
	}
	test := core.NotificationTest("Salon", "en", time.Now())
	if test.Event != core.EventTest || test.Tone != core.ToneTest || test.Title() != "Test from sorraa" || !strings.Contains(test.Body, "(Salon)") {
		t.Fatalf("test = %+v", test)
	}
}

func TestAPersonIsToldARequestOnceItIsServed(t *testing.T) {
	person := core.NotificationSchema{Events: core.PersonEvents()}
	machine := core.NotificationSchema{Events: core.EventKinds(), WholeHistory: true}
	change := func(state core.RequestState) core.DeliveredEvent {
		return core.DeliveredEvent{Event: core.Event{Kind: core.EventRequestChanged, Message: core.RequestChangeMessage(3, state)}}
	}

	if !person.Tells(change(core.RequestAvailable)) || person.Tells(change(core.RequestProcessing)) || person.Tells(change(core.RequestPartial)) {
		t.Fatal("a person is told a request only once it is wholly served")
	}
	if !machine.Tells(change(core.RequestProcessing)) {
		t.Fatal("a machine is told every change")
	}
	if !person.Tells(core.DeliveredEvent{Event: core.Event{Kind: core.EventRequested}}) {
		t.Fatal("a request made is told")
	}
	if got := core.RequestStateOf("request 3 is now partial"); got != core.RequestPartial {
		t.Fatalf("state = %q", got)
	}
}

func TestTitleLinkLeadsToSorraaOrToTMDb(t *testing.T) {
	film := core.DeliveredEvent{Event: core.Event{MediaID: 654, MediaTitle: "Un bon avocat"}, MediaKind: core.MediaKindMovie, TMDBID: 1616419}
	series := core.DeliveredEvent{Event: core.Event{MediaTitle: "Lost"}, MediaKind: core.MediaKindSeries, TMDBID: 4607}
	health := core.DeliveredEvent{Event: core.Event{Kind: core.EventHealthDegraded}}

	cases := []struct {
		address string
		event   core.DeliveredEvent
		want    string
	}{
		{"http://192.168.1.10:8787/", film, "http://192.168.1.10:8787/media/654"},
		{"", film, "https://www.themoviedb.org/movie/1616419"},
		{"http://sorraa.lan", series, "https://www.themoviedb.org/tv/4607"},
		{"http://sorraa.lan", health, "http://sorraa.lan"},
		{"", health, ""},
	}
	for _, tc := range cases {
		if got := core.TitleLink(tc.address, tc.event); got != tc.want {
			t.Errorf("TitleLink(%q, %q) = %q, want %q", tc.address, tc.event.MediaTitle, got, tc.want)
		}
	}
}

func TestFormatSizeAsPeopleReadIt(t *testing.T) {
	cases := []struct {
		language string
		bytes    int64
		want     string
	}{
		{"fr", 4324986318, "4,0 Go"},
		{"fr", 11551605916, "11 Go"},
		{"en", 536870912, "512 MB"},
		{"en", 900, "900 B"},
	}
	for _, tc := range cases {
		if got := core.FormatSize(tc.language, tc.bytes); got != tc.want {
			t.Errorf("FormatSize(%s, %d) = %q, want %q", tc.language, tc.bytes, got, tc.want)
		}
	}
}

func TestALiveMessageFollowsItsDownload(t *testing.T) {
	grabbed := daredevilGrab()
	live := core.LiveMessage{GrabID: 466}

	cases := []struct {
		name     string
		live     core.LiveMessage
		state    core.GrabProgress
		stage    core.DownloadStage
		tone     core.MessageTone
		headline string
		progress string
		field    core.MessageField
	}{
		{
			name: "taken", live: live, state: core.GrabProgress{Status: core.GrabSent, Size: 4324986318},
			stage: core.StageTaken, tone: core.ToneGrab, headline: "Amélioration proposée",
		},
		{
			name: "downloading", live: live,
			state: core.GrabProgress{Status: core.GrabDownloading, Progress: 0.42, Size: 4324986318, Left: 2508492064, ETA: 12 * time.Minute},
			stage: core.StageDownloading, tone: core.ToneImport, headline: "Téléchargement · 42 %",
			progress: "████░░░░░░ · 1,7 Go / 4,0 Go · 12 min restantes",
		},
		{
			name: "stalled", live: live, state: core.GrabProgress{Status: core.GrabStalled, Progress: 0.8, Size: 4324986318, Left: 864997263},
			stage: core.StageDownloading, tone: core.ToneImport, headline: "Téléchargement · 80 %", progress: "████████░░ · 3,2 Go / 4,0 Go · bloqué",
		},
		{
			name: "downloaded", live: live, state: core.GrabProgress{Status: core.GrabCompleted, Progress: 1, Size: 4324986318},
			stage: core.StageDownloaded, tone: core.ToneImport, headline: "En attente d'import",
			progress: "██████████ · 4,0 Go / 4,0 Go · téléchargé",
		},
		{
			name: "downloaded, with the time it took", live: live,
			state: core.GrabProgress{Status: core.GrabCompleted, Progress: 1, Size: 4324986318, Downloaded: grabbed.At.Add(12*time.Minute + 5*time.Second)},
			stage: core.StageDownloaded, tone: core.ToneImport, headline: "En attente d'import",
			progress: "██████████ · 4,0 Go / 4,0 Go · téléchargé", field: core.MessageField{Name: "Temps mis", Value: "12 min 05 s"},
		},
		{
			name: "imported, replacing a file", live: core.LiveMessage{GrabID: 466, Files: 1, Upgraded: true, File: "Saison 01/Daredevil - S01 E05.mkv"},
			state: core.GrabProgress{Status: core.GrabImported, Progress: 1}, stage: core.StageImported, tone: core.ToneUpgrade, headline: "Amélioré",
			field: core.MessageField{Name: "Fichier", Value: "Daredevil - S01 E05.mkv"},
		},
		{
			name: "failed", live: core.LiveMessage{GrabID: 466, Reason: "marked as failed by the user"},
			state: core.GrabProgress{Status: core.GrabFailed}, stage: core.StageFailed, tone: core.ToneFailure, headline: "Téléchargement échoué",
			field: core.MessageField{Name: "Raison", Value: "marquée en échec par l’utilisateur"},
		},
		{
			name: "import failed", live: core.LiveMessage{GrabID: 466, Reason: "no room"},
			state: core.GrabProgress{Status: core.GrabImportFailed, Progress: 1}, stage: core.StageImportFailed, tone: core.ToneFailure, headline: "Import échoué",
			field: core.MessageField{Name: "Raison", Value: "no room"},
		},
		{
			// Nothing went wrong: the library holds as good (ADR 0084).
			name: "unneeded", live: core.LiveMessage{GrabID: 466, Reason: "as good is held"},
			state: core.GrabProgress{Status: core.GrabUnneeded, Progress: 1}, stage: core.StageUnneeded, tone: core.ToneImport,
			headline: "Rien de mieux dans ce téléchargement", field: core.MessageField{Name: "Raison", Value: "as good is held"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.state.Stage(); got != tc.stage {
				t.Fatalf("stage = %q, want %q", got, tc.stage)
			}
			message := core.LiveNotification(grabbed, tc.live, tc.state, "fr")
			if message.Tone != tc.tone || message.Headline != tc.headline || message.Progress != tc.progress || message.LiveKey != "grab-466" {
				t.Fatalf("message = %+v", message)
			}
			if message.Subject != "Daredevil : Born Again S01E05" {
				t.Fatalf("subject = %q: the message stays that of its grab", message.Subject)
			}
			if tc.field != (core.MessageField{}) && !slices.Contains(message.Fields, tc.field) {
				t.Fatalf("fields = %v, want %v among them", message.Fields, tc.field)
			}
		})
	}
}

func TestALiveMessageChangesWhenItsDownloadMoves(t *testing.T) {
	now := time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)
	live := core.LiveMessage{Stage: core.StageDownloading, Progress: 0.40, UpdatedAt: now.Add(-20 * time.Second)}

	if live.Due(core.StageDownloading, 0.40, now) || live.Due(core.StageDownloading, 0.42, now) {
		t.Fatal("a small move soon after the last change waits")
	}
	if !live.Due(core.StageDownloading, 0.45, now) || !live.Due(core.StageImported, 0.40, now) {
		t.Fatal("a move of 5 points or a new stage changes the message")
	}
	if !live.Due(core.StageDownloading, 0.41, now.Add(time.Minute)) {
		t.Fatal("any move changes the message a minute later")
	}

	folded := core.LiveMessage{}
	if !folded.Fold(core.DeliveredEvent{Event: core.Event{Kind: core.EventImported, Message: "a.mkv"}}) ||
		!folded.Fold(core.DeliveredEvent{Event: core.Event{Kind: core.EventUpgraded, Message: "b.mkv"}}) ||
		folded.Fold(core.DeliveredEvent{Event: core.Event{Kind: core.EventRenamed}}) {
		t.Fatal("imports and failures of the grab are folded, nothing else")
	}
	if folded.Files != 2 || !folded.Upgraded || folded.File != "b.mkv" {
		t.Fatalf("folded = %+v", folded)
	}
}

func TestAMessageFollowsAnImport(t *testing.T) {
	started := daredevilGrab()
	started.Kind, started.ID = core.EventImportStarted, 11300
	const gb = int64(1) << 30
	run := core.ImportRun{
		ImportProgress: core.ImportProgress{Files: 10, FilesDone: 3, Bytes: 20 * gb, BytesDone: 8 * gb},
		Step:           core.ImportCopying, Speed: 24 << 20, ETA: 8*time.Minute + 30*time.Second,
	}
	with := func(change func(*core.ImportRun)) *core.ImportRun {
		changed := run
		change(&changed)

		return &changed
	}
	importing := core.LiveMessage{GrabID: 466, Phase: core.LiveImport}

	cases := []struct {
		name     string
		live     core.LiveMessage
		state    core.GrabProgress
		stage    core.DownloadStage
		tone     core.MessageTone
		headline string
		progress string
		field    core.MessageField
	}{
		{
			name: "copying", live: importing, state: core.GrabProgress{Status: core.GrabCompleted, Run: &run},
			stage: core.StageImporting, tone: core.ToneImport, headline: "Import en cours · 40 %",
			progress: "████░░░░░░ · 8,0 Go / 20 Go · 24 Mo/s · 8 min restantes", field: core.MessageField{Name: "Fichier", Value: "4 sur 10"},
		},
		{
			name: "before its first bytes", live: importing,
			state: core.GrabProgress{Status: core.GrabCompleted, Run: with(func(r *core.ImportRun) { r.BytesDone, r.Speed, r.ETA = 0, 0, 0 })},
			stage: core.StageImporting, tone: core.ToneImport, headline: "Import en cours", progress: "░░░░░░░░░░ · 0 o / 20 Go",
		},
		{
			name: "stuck", live: importing,
			state: core.GrabProgress{Status: core.GrabCompleted, Run: with(func(r *core.ImportRun) { r.Speed, r.Idle = 0, 95*time.Second })},
			stage: core.StageImporting, tone: core.ToneImport, headline: "Import en cours · 40 %",
			progress: "████░░░░░░ · 8,0 Go / 20 Go · rien n'est écrit depuis 1 min 35 s",
		},
		{
			name: "being put on disk", live: importing,
			state: core.GrabProgress{Status: core.GrabCompleted, Run: with(func(r *core.ImportRun) { r.Step = core.ImportFlushing })},
			stage: core.StageImporting, tone: core.ToneImport, headline: "Import en cours · 40 %",
			progress: "████░░░░░░ · 8,0 Go / 20 Go · écriture finale sur le disque",
		},
		{
			name: "imported, with the time it took", live: core.LiveMessage{GrabID: 466, Phase: core.LiveImport, Files: 10},
			state: core.GrabProgress{Status: core.GrabImported, Since: started.At.Add(14*time.Minute + 5*time.Second)},
			stage: core.StageImported, tone: core.ToneImport, headline: "Importé", field: core.MessageField{Name: "Temps mis", Value: "14 min 05 s"},
		},
		{
			name: "imported over another file", live: core.LiveMessage{GrabID: 466, Phase: core.LiveImport, Files: 1, Upgraded: true, File: "a.mkv"},
			state: core.GrabProgress{Status: core.GrabImported, Since: started.At.Add(time.Hour + 65*time.Second)},
			stage: core.StageImported, tone: core.ToneUpgrade, headline: "Importé", field: core.MessageField{Name: "Temps mis", Value: "1 h 01 min"},
		},
		{
			name: "failed", live: core.LiveMessage{GrabID: 466, Phase: core.LiveImport, Reason: "no room"},
			state: core.GrabProgress{Status: core.GrabImportFailed},
			stage: core.StageImportFailed, tone: core.ToneFailure, headline: "Import échoué", field: core.MessageField{Name: "Raison", Value: "no room"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.state.StageIn(core.LiveImport); got != tc.stage {
				t.Fatalf("stage = %q, want %q", got, tc.stage)
			}
			message := core.LiveNotification(started, tc.live, tc.state, "fr")
			if message.Tone != tc.tone || message.Headline != tc.headline || message.Progress != tc.progress || message.LiveKey != "import-11300" {
				t.Fatalf("message = %+v", message)
			}
			if tc.field != (core.MessageField{}) && !slices.Contains(message.Fields, tc.field) {
				t.Fatalf("fields = %v, want %v among them", message.Fields, tc.field)
			}
		})
	}

	left := core.DownloadedNotification(daredevilGrab(), core.GrabProgress{Status: core.GrabImported, Size: 4324986318}, "fr")
	if left.Headline != "Téléchargé" || left.Tone != core.ToneImport || left.Progress != "██████████ · 4,0 Go / 4,0 Go · téléchargé" {
		t.Errorf("message left = %+v, want the grab, downloaded", left)
	}
	if slices.ContainsFunc(left.Fields, func(f core.MessageField) bool { return f.Name == "Temps mis" }) {
		t.Errorf("fields = %v, want no time for a download whose end is not known", left.Fields)
	}
	timed := core.DownloadedNotification(daredevilGrab(), core.GrabProgress{
		Status: core.GrabImported, Size: 4324986318, Downloaded: daredevilGrab().At.Add(14 * time.Minute), Since: daredevilGrab().At.Add(time.Hour),
	}, "fr")
	if at := slices.Index(timed.Fields, core.MessageField{Name: "Temps mis", Value: "14 min 00 s"}); at < 1 || timed.Fields[at-1].Name != "Client" {
		t.Errorf("fields = %v, want the time the download took, after its client", timed.Fields)
	}

	grabbedAt := daredevilGrab().At
	available := core.AvailableNotification(started, core.LiveMessage{Files: 10}, nil, grabbedAt, grabbedAt.Add(time.Hour+25*time.Minute), "fr")
	if available.Headline != "Disponible" || available.Tone != core.ToneAvailable || available.Release != "" || available.Progress != "" ||
		available.Subject != "Daredevil : Born Again S01E05" || available.LiveKey != "available-11300" {
		t.Errorf("available = %+v", available)
	}
	if last := available.Fields[len(available.Fields)-1]; last != (core.MessageField{Name: "Disponible en", Value: "1 h 25 min"}) {
		t.Errorf("fields = %v, want last the time from the grab to the library", available.Fields)
	}
	request := core.DeliveredEvent{Event: core.Event{Kind: core.EventRequestChanged}, RequesterName: "Vico"}
	served := core.AvailableNotification(started, core.LiveMessage{Files: 1}, &request, time.Time{}, started.At, "fr")
	if !strings.HasPrefix(served.Body, "La demande de Vico est satisfaite") {
		t.Errorf("served = %q, want who asked for it", served.Body)
	}
	if slices.ContainsFunc(served.Fields, func(f core.MessageField) bool { return f.Name == "Disponible en" }) {
		t.Errorf("fields = %v, want no time when the grab is not known", served.Fields)
	}
}
