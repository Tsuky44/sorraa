package core

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// MessageTone is what a message is about, which a service shows as a colour,
// a mark or a priority (ADR 0053).
type MessageTone string

// The tones of a message, one per event a person reads.
const (
	ToneRequest        MessageTone = "request"
	ToneGrab           MessageTone = "grab"
	ToneImport         MessageTone = "import"
	ToneAvailable      MessageTone = "available"
	ToneUpgrade        MessageTone = "upgrade"
	ToneFailure        MessageTone = "failure"
	ToneHealthProblem  MessageTone = "health_problem"
	ToneHealthRestored MessageTone = "health_restored"
	ToneRename         MessageTone = "rename"
	ToneDelete         MessageTone = "delete"
	ToneTest           MessageTone = "test"
	// ToneOther is for what only a machine is told: a search without
	// result, a request that changed without being served.
	ToneOther MessageTone = "other"
)

// MessageTones lists the tones, in the order of a legend.
func MessageTones() []MessageTone {
	return []MessageTone{
		ToneRequest, ToneGrab, ToneImport, ToneAvailable, ToneUpgrade, ToneFailure,
		ToneHealthProblem, ToneHealthRestored, ToneRename, ToneDelete, ToneTest, ToneOther,
	}
}

// The languages a message is written in.
const (
	LanguageFrench  = "fr"
	LanguageEnglish = "en"
)

// MessageField is a named value a message shows beside its body.
type MessageField struct {
	Name  string
	Value string
}

// NotificationMessage is an event told to a person, made once and put by
// each connector in the shape of its service (ADR 0043, ADR 0053).
type NotificationMessage struct {
	// EventID is the event in the history; 0 for a test.
	EventID int64
	Event   EventKind
	At      time.Time
	// Language is the language the message is written in.
	Language string
	Tone     MessageTone
	// Headline says what happened: "Release prise", "Téléchargement · 42 %".
	Headline string
	// Subject names what it happened to: the media, the year of a film, its
	// season or its episode; empty for an event about no media.
	Subject string
	// Episode is the title of the episode the event is about, when it has
	// one.
	Episode string
	// Release is the name of the release the event is about; may be empty.
	Release string
	// Body says the rest: a sentence, a path, the problems of the health,
	// one per line; may be empty.
	Body string
	// Progress shows how far a download is, for a message that follows one.
	Progress string
	Fields   []MessageField
	// PosterURL is the poster of the title, when the connection shows it.
	PosterURL string
	// Link is the page of the title, in sorraa or on TMDb; may be empty.
	Link string
	// LiveKey names what a message follows, for a service that changes the
	// message as it moves: a grab (ADR 0053), or a health problem until it
	// is over (ADR 0071). Empty for a message told once.
	LiveKey string
	// Payload is the body a machine receives: the WebhookPayload of the
	// event, in JSON.
	Payload []byte
}

// Title is the headline and the subject on one line, for a service that
// shows one title: "Release prise · Daredevil : Born Again S01E05".
func (m NotificationMessage) Title() string {
	if m.Subject == "" {
		return m.Headline
	}

	return m.Headline + " · " + m.Subject
}

// Separator is what joins a name and what it names in the language of the
// message: " : " in French, ": " in English.
func (m NotificationMessage) Separator() string {
	if m.Language == LanguageEnglish {
		return ": "
	}

	return " : "
}

// Details are the lines of the message after its title, as plain text: the
// episode, the release, the body, the progress, then the fields.
func (m NotificationMessage) Details() []string {
	var lines []string
	for _, line := range []string{m.Episode, m.Release, m.Body, m.Progress} {
		if line != "" {
			lines = append(lines, line)
		}
	}
	for _, field := range m.Fields {
		lines = append(lines, field.Name+m.Separator()+field.Value)
	}

	return lines
}

// Text is the message as plain text: its title, then its details, one per
// line.
func (m NotificationMessage) Text() string {
	return strings.Join(append([]string{m.Title()}, m.Details()...), "\n")
}

// labelledIn joins a name and what it names, with the colon of the
// language.
func labelledIn(language, name, value string) string {
	return name + NotificationMessage{Language: language}.Separator() + value
}

// The keys of the words that are not events.
const (
	wordAvailable     = "available"
	wordProposed      = "grabbed.upgrade"
	wordImporting     = "importing"
	wordDownloading   = "downloading"
	wordWaitingImport = "waiting.import"
	wordDownloaded    = "downloaded"
	wordUnneeded      = "unneeded"
	wordRequestedBy   = "requested.by"
	wordRequestedAnon = "requested.anon"
	wordAvailableBy   = "available.by"
	wordAvailableAnon = "available.anon"
)

// messageWords are the words of the messages, per language.
var messageWords = map[string]map[string]string{
	LanguageFrench: {
		string(EventSearched):                   "Recherche sans résultat",
		string(EventRequested):                  "Demandé",
		string(EventGrabbed):                    "Release prise",
		string(EventImportStarted):              "Import en cours",
		string(EventImported):                   "Importé",
		string(EventUpgraded):                   "Amélioré",
		string(EventDownloadFailed):             "Téléchargement échoué",
		string(EventDownloadStuck):              "Téléchargements bloqués",
		"stuck.body":                            "%s torrents sont bloqués depuis plus de 24 h : plus aucune release n'est cherchée. Relance la recherche depuis l'Activité.",
		string(EventImportFailed):               "Import échoué",
		string(EventRequestChanged):             "Demande modifiée",
		string(EventHealthDegraded):             "Problème de santé",
		string(EventHealthRestored):             "Santé rétablie",
		string(EventRenamed):                    "Renommé",
		string(EventDeleted):                    "Supprimé",
		string(EventTest):                       "Test de sorraa",
		wordAvailable:                           "Disponible",
		wordProposed:                            "Amélioration proposée",
		wordImporting:                           "Import en cours · %s",
		"available.new":                         "C'est dans la bibliothèque, prêt à regarder.",
		"available.upgraded":                    "La nouvelle version est dans la bibliothèque, prête à regarder.",
		"import.flushing":                       "écriture finale sur le disque",
		"import.finishing":                      "mise en place",
		"import.idle":                           "rien n'est écrit depuis %s",
		"speed":                                 "%s/s",
		"took":                                  "Temps mis",
		"available.took":                        "Disponible en",
		"file.of":                               "%d sur %d",
		wordDownloading:                         "Téléchargement · %s",
		wordWaitingImport:                       "En attente d'import",
		wordDownloaded:                          "téléchargé",
		"downloaded.title":                      "Téléchargé",
		wordUnneeded:                            "Rien de mieux dans ce téléchargement",
		wordRequestedBy:                         "Demandé par %s. Une recherche est lancée.",
		wordRequestedAnon:                       "Une recherche est lancée.",
		wordAvailableBy:                         "La demande de %s est satisfaite : tout ce qui a été demandé est dans la bibliothèque.",
		wordAvailableAnon:                       "La demande est satisfaite : tout ce qui a été demandé est dans la bibliothèque.",
		"test.body":                             "Cette connexion (%s) fonctionne : les évènements choisis arriveront ici.",
		"deleted.body":                          "Retiré de la bibliothèque.",
		"quality":                               "Qualité",
		"size":                                  "Taille",
		"indexer":                               "Indexeur",
		"client":                                "Client",
		"why":                                   "Pourquoi",
		"score":                                 "Score",
		"formats":                               "Formats",
		"replaces":                              "Remplace",
		"brings":                                "Apporte",
		"reason":                                "Raison",
		"next":                                  "Suite",
		"file":                                  "Fichier",
		"files":                                 "Fichiers",
		"files.deleted":                         "supprimés",
		"files.kept":                            "gardés",
		"files.renamed":                         "%d fichiers renommés",
		"library.renaming":                      "Renommage de la bibliothèque · %d %%",
		"library.renamed":                       "Bibliothèque renommée",
		"library.stopped":                       "Renommage arrêté",
		"library.files":                         "%s / %s fichiers",
		"library.failed":                        "%d fichiers renommés, %d échecs",
		"library.movies":                        "Films",
		"library.series":                        "Séries",
		"library.episodes":                      "Épisodes",
		"library.failures":                      "Échecs",
		"tidy.running":                          "Ménage de la bibliothèque · %d %%",
		"tidy.done":                             "Ménage terminé",
		"tidy.stopped":                          "Ménage arrêté",
		"tidy.items":                            "%s / %s éléments",
		"tidy.body":                             "%d éléments supprimés, %s libérés",
		"tidy.failed":                           "%d éléments supprimés, %d échecs, %s libérés",
		"tidy.deleted":                          "Supprimés",
		"tidy.replaced":                         "Remplacés",
		"tidy.freed":                            "Espace libéré",
		"tidy.where":                            "Destination",
		"tidy.trash":                            "Corbeille",
		"tidy.permanent":                        "Suppression définitive",
		"existing.running":                      "Import de l’existant en cours",
		"existing.done":                         "Import de l’existant terminé",
		"existing.progress":                     "%d titres · %d fichiers jusqu’ici",
		"existing.body":                         "%d fichiers ajoutés à %d titres",
		"existing.titles":                       "Titres",
		"existing.titleFiles":                   "%s : %d",
		"existing.more":                         "+%d",
		"existing.created":                      "Nouveaux dans la bibliothèque",
		"existing.files":                        "Fichiers",
		"existing.size":                         "Taille",
		"existing.qualities":                    "Qualités",
		"existing.skipped":                      "Fichiers ignorés",
		"files.imported":                        "%d fichiers importés",
		"season":                                ", saison %d",
		"healthy":                               "Tout fonctionne de nouveau.",
		"health.problem":                        "Problème",
		"health.lasted":                         "Durée",
		"weighed":                               "1re des %d acceptées sur %d pesées",
		"weighed.alone":                         "seule acceptée sur %d pesées",
		"trigger.manual":                        "Prise à la main",
		"trigger.search":                        "Recherche du titre",
		"trigger.retry":                         "Nouvelle tentative après un échec",
		"trigger.feed":                          "Flux RSS",
		"trigger.scheduled":                     "Recherche planifiée",
		"trigger.feed_gap":                      "Trou dans le flux",
		"trigger.new_unit":                      "Épisode tout juste sorti",
		"gain.language":                         "une langue voulue",
		"gain.tracks":                           "plus de pistes audio",
		"gain.quality":                          "une meilleure qualité",
		"gain.format_score":                     "un meilleur score de formats",
		"gain.revision":                         "une révision plus récente",
		"failure.blocked":                       "mise en liste noire",
		"failure.searched":                      "une autre release est cherchée",
		"failure.nothing":                       "pas de nouvelle recherche",
		"state.pending":                         "en attente",
		"state.processing":                      "en cours",
		"state.partial":                         "en partie servie",
		"state.available":                       "servie",
		"progress.left":                         "%s restantes",
		"progress.stalled":                      "bloqué",
		"progress.paused":                       "en pause",
		"progress.queued":                       "en file d’attente",
		"percent":                               "%d %%",
		"decimal":                               ",",
		"size.b":                                "o",
		"size.kb":                               "Ko",
		"size.mb":                               "Mo",
		"size.gb":                               "Go",
		"size.tb":                               "To",
		"days":                                  "%d j",
		string(HealthIndexerFailing):            "Un indexeur est en échec",
		string(HealthIndexerPaused):             "Un indexeur est laissé tranquille un moment",
		string(HealthNoIndexer):                 "Aucun indexeur n’est activé",
		string(HealthDownloadClientUnreachable): "Un client de téléchargement est injoignable",
		string(HealthNoDownloadClient):          "Aucun client de téléchargement n’est activé",
		string(HealthDownloadsStopped):          "Un client de téléchargement a arrêté des téléchargements sur une erreur",
		string(HealthRootFolderUnreachable):     "Un dossier racine est inaccessible",
		string(HealthRootFolderLowSpace):        "Un dossier racine est presque plein",
		string(HealthFilesMissing):              "Des fichiers de la bibliothèque ont disparu du disque",
		string(HealthFilesOrphaned):             "Des vidéos n’appartiennent à aucun média",
	},
	LanguageEnglish: {
		string(EventSearched):                   "Searched, nothing found",
		string(EventRequested):                  "Requested",
		string(EventGrabbed):                    "Grabbed",
		string(EventImportStarted):              "Importing",
		string(EventImported):                   "Imported",
		string(EventUpgraded):                   "Upgraded",
		string(EventDownloadFailed):             "Download failed",
		string(EventDownloadStuck):              "Downloads stuck",
		"stuck.body":                            "%s torrents have been stuck for over 24 h: no release is looked for any more. Relaunch the search from the Activity.",
		string(EventImportFailed):               "Import failed",
		string(EventRequestChanged):             "Request changed",
		string(EventHealthDegraded):             "Health issue",
		string(EventHealthRestored):             "Health restored",
		string(EventRenamed):                    "Renamed",
		string(EventDeleted):                    "Deleted",
		string(EventTest):                       "Test from sorraa",
		wordAvailable:                           "Available",
		wordProposed:                            "Upgrade proposed",
		wordImporting:                           "Importing · %s",
		"available.new":                         "In the library, ready to watch.",
		"available.upgraded":                    "The new version is in the library, ready to watch.",
		"import.flushing":                       "being put on disk",
		"import.finishing":                      "being put in place",
		"import.idle":                           "nothing written for %s",
		"speed":                                 "%s/s",
		"took":                                  "Time taken",
		"available.took":                        "Available after",
		"file.of":                               "%d of %d",
		wordDownloading:                         "Downloading · %s",
		wordWaitingImport:                       "Waiting for import",
		wordDownloaded:                          "downloaded",
		"downloaded.title":                      "Downloaded",
		wordUnneeded:                            "Nothing better in this download",
		wordRequestedBy:                         "Requested by %s. A search is under way.",
		wordRequestedAnon:                       "A search is under way.",
		wordAvailableBy:                         "The request of %s is served: everything asked for is in the library.",
		wordAvailableAnon:                       "The request is served: everything asked for is in the library.",
		"test.body":                             "This connection (%s) works: the events it was given will arrive here.",
		"deleted.body":                          "Taken out of the library.",
		"quality":                               "Quality",
		"size":                                  "Size",
		"indexer":                               "Indexer",
		"client":                                "Client",
		"why":                                   "Why",
		"score":                                 "Score",
		"formats":                               "Formats",
		"replaces":                              "Replaces",
		"brings":                                "Brings",
		"reason":                                "Reason",
		"next":                                  "Then",
		"file":                                  "File",
		"files":                                 "Files",
		"files.deleted":                         "deleted",
		"files.kept":                            "kept",
		"files.renamed":                         "%d files renamed",
		"library.renaming":                      "Renaming the library · %d %%",
		"library.renamed":                       "Library renamed",
		"library.stopped":                       "Rename stopped",
		"library.files":                         "%s / %s files",
		"library.failed":                        "%d files renamed, %d failed",
		"library.movies":                        "Movies",
		"library.series":                        "Series",
		"library.episodes":                      "Episodes",
		"library.failures":                      "Failures",
		"tidy.running":                          "Tidying the library · %d %%",
		"tidy.done":                             "Library tidied",
		"tidy.stopped":                          "Tidying stopped",
		"tidy.items":                            "%s / %s items",
		"tidy.body":                             "%d items removed, %s freed",
		"tidy.failed":                           "%d items removed, %d failed, %s freed",
		"tidy.deleted":                          "Removed",
		"tidy.replaced":                         "Replaced",
		"tidy.freed":                            "Space freed",
		"tidy.where":                            "Destination",
		"tidy.trash":                            "Trash",
		"tidy.permanent":                        "Deleted for good",
		"existing.running":                      "Importing existing folders",
		"existing.done":                         "Existing folders imported",
		"existing.progress":                     "%d titles · %d files so far",
		"existing.body":                         "%d files added to %d titles",
		"existing.titles":                       "Titles",
		"existing.titleFiles":                   "%s: %d",
		"existing.more":                         "+%d",
		"existing.created":                      "New to the library",
		"existing.files":                        "Files",
		"existing.size":                         "Size",
		"existing.qualities":                    "Qualities",
		"existing.skipped":                      "Files skipped",
		"files.imported":                        "%d files imported",
		"season":                                ", season %d",
		"healthy":                               "Everything works again.",
		"health.problem":                        "Problem",
		"health.lasted":                         "Lasted",
		"weighed":                               "first of %d accepted out of %d weighed",
		"weighed.alone":                         "the only one accepted out of %d weighed",
		"trigger.manual":                        "Taken by hand",
		"trigger.search":                        "Search of the title",
		"trigger.retry":                         "Another try after a failure",
		"trigger.feed":                          "RSS feed",
		"trigger.scheduled":                     "Scheduled search",
		"trigger.feed_gap":                      "Gap in the feed",
		"trigger.new_unit":                      "Episode just out",
		"gain.language":                         "a wanted language",
		"gain.tracks":                           "more audio tracks",
		"gain.quality":                          "a better quality",
		"gain.format_score":                     "a better format score",
		"gain.revision":                         "a later revision",
		"failure.blocked":                       "blocklisted",
		"failure.searched":                      "another release is looked for",
		"failure.nothing":                       "no new search",
		"state.pending":                         "pending",
		"state.processing":                      "under way",
		"state.partial":                         "partly served",
		"state.available":                       "served",
		"progress.left":                         "%s left",
		"progress.stalled":                      "stalled",
		"progress.paused":                       "paused",
		"progress.queued":                       "queued",
		"percent":                               "%d%%",
		"decimal":                               ".",
		"size.b":                                "B",
		"size.kb":                               "KB",
		"size.mb":                               "MB",
		"size.gb":                               "GB",
		"size.tb":                               "TB",
		"days":                                  "%d d",
		string(HealthIndexerFailing):            "An indexer fails",
		string(HealthIndexerPaused):             "An indexer is left alone for a while",
		string(HealthNoIndexer):                 "No indexer is enabled",
		string(HealthDownloadClientUnreachable): "A download client cannot be reached",
		string(HealthNoDownloadClient):          "No download client is enabled",
		string(HealthDownloadsStopped):          "A download client stopped downloads on an error",
		string(HealthRootFolderUnreachable):     "A root folder cannot be reached",
		string(HealthRootFolderLowSpace):        "A root folder is nearly full",
		string(HealthFilesMissing):              "Files of the library are gone from disk",
		string(HealthFilesOrphaned):             "Videos belong to no media",
	},
}

// renamedCount reads the message of a rename of several files.
var renamedCount = regexp.MustCompile(`^(\d+) files$`)

// languageOf returns a language messages are written in: French for an
// unknown one.
func languageOf(language string) string {
	if _, ok := messageWords[language]; ok {
		return language
	}

	return LanguageFrench
}

// messageWordsOf returns the words of a language.
func messageWordsOf(language string) map[string]string {
	return messageWords[languageOf(language)]
}

// NotificationTest is the message a test sends to a connection.
func NotificationTest(connection, language string, at time.Time) NotificationMessage {
	w := messageWordsOf(language)

	return NotificationMessage{
		Event:    EventTest,
		At:       at,
		Language: languageOf(language),
		Tone:     ToneTest,
		Headline: w[string(EventTest)],
		Body:     fmt.Sprintf(w["test.body"], connection),
	}
}

// NotificationOf makes the message of an event in a language. It names the
// media and its episode, says the release, its quality, its size and where
// it came from, why it was taken and what it replaces, and why it failed.
func NotificationOf(event DeliveredEvent, language string) NotificationMessage {
	if event.Kind == EventLibraryRenamed && event.LibraryRename != nil {
		message := LibraryRenameNotification(*event.LibraryRename, language)
		message.EventID, message.Event, message.At = event.ID, event.Kind, event.At

		return message
	}
	if event.Kind == EventLibraryTidied && event.LibraryTidy != nil {
		message := LibraryTidyNotification(*event.LibraryTidy, language)
		message.EventID, message.Event, message.At = event.ID, event.Kind, event.At

		return message
	}
	if event.Kind == EventExistingImported && event.ExistingImport != nil {
		message := ExistingImportNotification(*event.ExistingImport, language)
		message.EventID, message.Event, message.At = event.ID, event.Kind, event.At

		return message
	}
	language = languageOf(language)
	w := messageWords[language]
	message := NotificationMessage{
		EventID:  event.ID,
		Event:    event.Kind,
		At:       event.At,
		Language: language,
		Tone:     toneOf(event),
		Headline: w[string(event.Kind)],
		Subject:  subjectOf(event, w),
	}
	if event.UnitKind == UnitKindEpisode {
		message.Episode = event.UnitTitle
	}
	words := messageWriter{language: language, w: w, event: event}

	switch event.Kind {
	case EventRequested:
		message.Body = words.byRequester(wordRequestedBy, wordRequestedAnon)
	case EventRequestChanged:
		state := RequestStateOf(event.Message)
		if state == RequestAvailable {
			message.Headline = w[wordAvailable]
			message.Body = words.byRequester(wordAvailableBy, wordAvailableAnon)
		} else if text, ok := w["state."+string(state)]; ok {
			message.Body = text
		}
	case EventGrabbed:
		message.Release = event.ReleaseName
		message.Fields = words.grabFields()
		if event.Choice != nil && event.Choice.Held != nil {
			message.Headline = w[wordProposed]
		}
	case EventImportStarted:
		message.Release = event.ReleaseName
		message.Fields = words.startFields()
	case EventImported, EventUpgraded:
		message.Release = event.ReleaseName
		message.Fields = words.importFields()
	case EventDownloadFailed, EventImportFailed:
		message.Release = event.ReleaseName
		message.Fields = words.failureFields(event.Message)
		if ReasonNotAnUpgrade.Said(event.Message) {
			message.Tone, message.Headline = ToneImport, w[wordUnneeded]
		}
	case EventDownloadStuck:
		message.Release = event.ReleaseName
		message.Body = fmt.Sprintf(w["stuck.body"], event.Message)
	case EventRenamed:
		if match := renamedCount.FindStringSubmatch(event.Message); match != nil {
			count, _ := strconv.Atoi(match[1])
			message.Body = fmt.Sprintf(w["files.renamed"], count)
		} else {
			message.Body = event.Message
		}
	case EventDeleted:
		message.Body = w["deleted.body"]
		switch event.Message {
		case DeletedWithFiles:
			message.Fields = append(message.Fields, MessageField{Name: w["files"], Value: w["files.deleted"]})
		case DeletedFilesKept:
			message.Fields = append(message.Fields, MessageField{Name: w["files"], Value: w["files.kept"]})
		}
	case EventHealthDegraded:
		message.Body = words.healthIssues(event.Message)
	case EventHealthRestored:
		message.Body = w["healthy"]
	default:
		message.Release = event.ReleaseName
		message.Body = event.Message
	}

	return message
}

// toneOf is the tone of an event: a change of a request is "available" once
// the request is served.
func toneOf(event DeliveredEvent) MessageTone {
	switch event.Kind {
	case EventRequested:
		return ToneRequest
	case EventGrabbed:
		return ToneGrab
	case EventImported, EventImportStarted, EventExistingImported:
		return ToneImport
	case EventUpgraded:
		return ToneUpgrade
	case EventDownloadFailed, EventDownloadStuck, EventImportFailed:
		return ToneFailure
	case EventHealthDegraded:
		return ToneHealthProblem
	case EventHealthRestored:
		return ToneHealthRestored
	case EventRenamed, EventLibraryRenamed:
		return ToneRename
	case EventDeleted, EventLibraryTidied:
		return ToneDelete
	case EventRequestChanged:
		if RequestStateOf(event.Message) == RequestAvailable {
			return ToneAvailable
		}
	}

	return ToneOther
}

// subjectOf names what an event is about: the media, its year for a film,
// and the episode or the season.
func subjectOf(event DeliveredEvent, w map[string]string) string {
	title := event.MediaTitle
	if title == "" {
		return ""
	}
	if event.MediaKind == MediaKindMovie && event.Year > 0 {
		title += fmt.Sprintf(" (%d)", event.Year)
	}
	switch event.UnitKind {
	case UnitKindEpisode:
		title += fmt.Sprintf(" S%02dE%02d", event.Season, event.Episode)
	case UnitKindSeason:
		title += fmt.Sprintf(w["season"], event.Season)
	}

	return title
}

// messageWriter writes the parts of the message of an event.
type messageWriter struct {
	language string
	w        map[string]string
	event    DeliveredEvent
}

func (m messageWriter) field(key, value string) MessageField {
	return MessageField{Name: m.w[key], Value: value}
}

// byRequester is the sentence of a request, naming who made it when that
// is known.
func (m messageWriter) byRequester(named, anonymous string) string {
	if m.event.RequesterName == "" {
		return m.w[anonymous]
	}

	return fmt.Sprintf(m.w[named], m.event.RequesterName)
}

// releaseFields are the quality, the score, the size and where the release
// came from and went to.
func (m messageWriter) releaseFields() []MessageField {
	var fields []MessageField
	if m.event.Quality != "" {
		fields = append(fields, m.field("quality", qualityName(m.event.Quality, m.event.MediaKind)))
	}
	if score := m.score(); score != "" {
		fields = append(fields, m.field("score", score))
	}
	if m.event.Size > 0 {
		fields = append(fields, m.field("size", FormatSize(m.language, m.event.Size)))
	}
	if m.event.Indexer != "" {
		fields = append(fields, m.field("indexer", m.event.Indexer))
	}
	if m.event.DownloadClient != "" {
		fields = append(fields, m.field("client", m.event.DownloadClient))
	}

	return fields
}

// grabFields say the release, why it was taken, what it replaces and what
// it brings (ADR 0039).
func (m messageWriter) grabFields() []MessageField {
	fields := m.releaseFields()
	choice := m.event.Choice
	if choice == nil {
		return fields
	}
	if formats := m.formats(choice.Decision.Formats); formats != "" {
		fields = append(fields, m.field("formats", formats))
	}
	why := m.w["trigger."+string(choice.Trigger)]
	switch {
	case choice.Weighed > 0 && choice.Accepted > 1:
		why = joinNonEmpty(", ", why, fmt.Sprintf(m.w["weighed"], choice.Accepted, choice.Weighed))
	case choice.Weighed > 0:
		why = joinNonEmpty(", ", why, fmt.Sprintf(m.w["weighed.alone"], choice.Weighed))
	}
	if why != "" {
		fields = append(fields, m.field("why", why))
	}

	return append(fields, m.replacedFields()...)
}

// startFields say the release an import places, and what it replaces and
// brings.
func (m messageWriter) startFields() []MessageField {
	fields := m.releaseFields()
	if choice := m.event.Choice; choice != nil {
		if formats := m.formats(choice.Decision.Formats); formats != "" {
			fields = append(fields, m.field("formats", formats))
		}
	}

	return append(fields, m.replacedFields()...)
}

// replacedFields are the file the release was taken to replace and what it
// brings over it.
func (m messageWriter) replacedFields() []MessageField {
	choice := m.event.Choice
	if choice == nil || choice.Held == nil {
		return nil
	}
	fields := []MessageField{m.field("replaces", m.heldName(*choice.Held))}
	if gains := m.gains(choice.Gains); gains != "" {
		fields = append(fields, m.field("brings", gains))
	}

	return fields
}

// importFields say the release, the file it replaces and what it brings
// for an upgrade, and where the file went.
func (m messageWriter) importFields() []MessageField {
	fields := m.releaseFields()
	if replacement := m.event.Replacement; m.event.Kind == EventUpgraded && replacement != nil {
		if replacement.Replaced != nil {
			fields = append(fields, m.field("replaces", m.heldName(*replacement.Replaced)))
		}
		if gains := m.gains(replacement.Gains); gains != "" {
			fields = append(fields, m.field("brings", gains))
		}
	}
	if m.event.Message != "" {
		fields = append(fields, m.field("file", fileName(m.event.Message)))
	}

	return fields
}

// failureFields say why a release failed, in the language of the message,
// and what that led to, then the release.
func (m messageWriter) failureFields(reason string) []MessageField {
	var fields []MessageField
	if reason != "" {
		fields = append(fields, m.field("reason", failureReasonIn(m.language, reason)))
	}
	if failure := m.event.Failure; failure != nil {
		next := joinNonEmpty(", ", m.when(failure.Blocklisted, "failure.blocked"), m.when(failure.SearchedAgain, "failure.searched"))
		if next == "" {
			next = m.w["failure.nothing"]
		}
		fields = append(fields, m.field("next", next))
	}

	return append(fields, m.releaseFields()...)
}

func (m messageWriter) when(condition bool, key string) string {
	if !condition {
		return ""
	}

	return m.w[key]
}

// heldName names a file held by its quality; its score is said with the
// score of the release.
func (m messageWriter) heldName(held HeldFile) string {
	return qualityName(held.Quality, m.event.MediaKind)
}

// score says the format score of the release and, for one that replaces a
// file, the score of that file before it and the difference: "1000 → 2960
// (+1960)". Nothing when neither has a score nor a format.
func (m messageWriter) score() string {
	var (
		after   int
		before  *int
		formats bool
	)
	switch {
	case m.event.Replacement != nil:
		after = m.event.Replacement.File.FormatScore
		if replaced := m.event.Replacement.Replaced; replaced != nil && m.event.Kind == EventUpgraded {
			before = &replaced.FormatScore
		}
	case m.event.Choice != nil:
		after, formats = m.event.Choice.Decision.FormatScore, len(m.event.Choice.Decision.Formats) > 0
		if held := m.event.Choice.Held; held != nil {
			before = &held.FormatScore
		}
	default:
		return ""
	}
	switch {
	case after == 0 && !formats && (before == nil || *before == 0):
		return ""
	case before == nil:
		return strconv.Itoa(after)
	}

	return fmt.Sprintf("%d → %d (%+d)", *before, after, after-*before)
}

// formats lists the custom formats that score, the highest first, each with
// what it adds: "MULTi +1000, 1080p +500".
func (m messageWriter) formats(matched []FormatMatch) string {
	scoring := slices.DeleteFunc(slices.Clone(matched), func(f FormatMatch) bool { return f.Forbidden || f.Score == 0 })
	slices.SortStableFunc(scoring, func(a, b FormatMatch) int { return b.Score - a.Score })
	parts := make([]string, 0, len(scoring))
	for _, format := range scoring {
		parts = append(parts, fmt.Sprintf("%s %+d", format.Name, format.Score))
	}

	return strings.Join(parts, ", ")
}

// gains says what a file brings over the one it replaces.
func (m messageWriter) gains(gains []UpgradeGain) string {
	parts := make([]string, 0, len(gains))
	for _, gain := range gains {
		if text, ok := m.w["gain."+string(gain)]; ok {
			parts = append(parts, text)
		}
	}

	return strings.Join(parts, ", ")
}

// healthIssues writes the problems of the health in words, one per line,
// from the message of the event: codes, each followed by what it is about
// in brackets, separated by semicolons.
func (m messageWriter) healthIssues(message string) string {
	var lines []string
	for _, part := range strings.Split(message, "; ") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		code, subject := part, ""
		if open := strings.Index(part, " ("); open > 0 && strings.HasSuffix(part, ")") {
			code, subject = part[:open], part[open+2:len(part)-1]
		}
		text, ok := m.w[code]
		if !ok {
			text = code
		}
		if subject != "" {
			text = labelledIn(m.language, text, subject)
		}
		lines = append(lines, text)
	}

	return strings.Join(lines, "\n")
}

// qualityName writes a quality as people read it: WEBDL-2160p.
func qualityName(quality Quality, kind MediaKind) string {
	if name := arrQualityTitle(quality, kind); name != "" {
		return name
	}

	return string(quality)
}

// fileName is the last part of a path.
func fileName(path string) string {
	if i := strings.LastIndexAny(path, `/\`); i >= 0 {
		return path[i+1:]
	}

	return path
}

func joinNonEmpty(separator string, parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}

	return strings.Join(kept, separator)
}

// FormatSize writes a number of bytes as people read it in a language:
// 4,0 Go, 397 Go, 512 Mo.
func FormatSize(language string, bytes int64) string {
	w := messageWordsOf(language)
	units := []string{w["size.b"], w["size.kb"], w["size.mb"], w["size.gb"], w["size.tb"]}
	value, unit := float64(bytes), 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	digits := 0
	if unit > 0 && value < 10 {
		digits = 1
	}
	number := strconv.FormatFloat(value, 'f', digits, 64)

	return strings.Replace(number, ".", w["decimal"], 1) + " " + units[unit]
}

// formatDuration writes a time left: 12 min, 1 h 05, 3 j.
func formatDuration(w map[string]string, left time.Duration) string {
	switch {
	case left < time.Minute:
		return "< 1 min"
	case left < time.Hour:
		return fmt.Sprintf("%d min", int(left/time.Minute))
	case left < 24*time.Hour:
		return fmt.Sprintf("%d h %02d", int(left/time.Hour), int(left%time.Hour/time.Minute))
	default:
		return fmt.Sprintf(w["days"], int(left/(24*time.Hour)))
	}
}

// percentOf is the progress of a download in whole points, never 100 before
// it is done.
func percentOf(progress float64) int {
	return int(math.Floor(math.Max(0, math.Min(1, progress)) * 100))
}

// TitleLink is the page of the title an event is about: in sorraa when its
// address is known and the title is still in the library, otherwise on
// TMDb. An event about no title links to sorraa.
func TitleLink(address string, event DeliveredEvent) string {
	address = strings.TrimSuffix(address, "/")
	if address != "" && event.MediaID != 0 {
		return address + "/media/" + strconv.FormatInt(event.MediaID, 10)
	}
	if event.TMDBID != 0 {
		switch event.MediaKind {
		case MediaKindMovie:
			return "https://www.themoviedb.org/movie/" + strconv.FormatInt(event.TMDBID, 10)
		case MediaKindSeries:
			return "https://www.themoviedb.org/tv/" + strconv.FormatInt(event.TMDBID, 10)
		}
	}
	if event.MediaTitle == "" {
		return address
	}

	return ""
}
