package core

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// MessageTone is what a message is about, which a service shows as a colour
// or a priority.
type MessageTone string

// The tones of a message.
const (
	ToneGrab    MessageTone = "grab"
	ToneImport  MessageTone = "import"
	ToneUpgrade MessageTone = "upgrade"
	ToneFailure MessageTone = "failure"
	ToneHealth  MessageTone = "health"
	ToneOther   MessageTone = "other"
)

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
// each connector in the shape of its service (ADR 0043).
type NotificationMessage struct {
	// EventID is the event in the history; 0 for a test.
	EventID int64
	Event   EventKind
	At      time.Time
	// Language is the language the message is written in.
	Language string
	Tone     MessageTone
	Title    string
	// Body is the release, the reason or the path the event is about; may be
	// empty.
	Body   string
	Fields []MessageField
	// PosterURL is the poster of the title, when the connection shows it.
	PosterURL string
	// Payload is the body a machine receives: the WebhookPayload of the
	// event, in JSON.
	Payload []byte
}

// Text is the message as plain text: its title, its body and its fields,
// one per line.
func (m NotificationMessage) Text() string {
	var text strings.Builder
	text.WriteString(m.Title)
	if m.Body != "" {
		text.WriteString("\n")
		text.WriteString(m.Body)
	}
	for _, field := range m.Fields {
		text.WriteString("\n" + labelled(m.Language, field.Name, field.Value))
	}

	return text.String()
}

// labelled joins a name and what it names, with the colon of the language.
func labelled(language, name, value string) string {
	if language == LanguageEnglish {
		return name + ": " + value
	}

	return name + " : " + value
}

// messageWords are the words of the messages, per language.
var messageWords = map[string]map[string]string{
	LanguageFrench: {
		string(EventSearched):       "Recherche sans résultat",
		string(EventGrabbed):        "Release prise",
		string(EventImported):       "Importé",
		string(EventUpgraded):       "Amélioré",
		string(EventDownloadFailed): "Téléchargement échoué",
		string(EventImportFailed):   "Import échoué",
		string(EventRequestChanged): "Demande modifiée",
		string(EventHealthDegraded): "Problème de santé",
		string(EventHealthRestored): "Santé rétablie",
		string(EventRenamed):        "Renommé",
		string(EventDeleted):        "Supprimé",
		string(EventTest):           "Test de sorraa",
		"test.body":                 "Cette connexion (%s) fonctionne : les évènements choisis arriveront ici.",
		"quality":                   "Qualité",
		"source":                    "Source",
		"reason":                    "Raison",
		"file":                      "Fichier",
		"files":                     "Fichiers",
		"files.deleted":             "supprimés",
		"files.kept":                "gardés",
		"files.renamed":             "%d fichiers renommés",
		"season":                    "Saison %d",
		"healthy":                   "Tout fonctionne de nouveau.",
	},
	LanguageEnglish: {
		string(EventSearched):       "Searched, nothing found",
		string(EventGrabbed):        "Grabbed",
		string(EventImported):       "Imported",
		string(EventUpgraded):       "Upgraded",
		string(EventDownloadFailed): "Download failed",
		string(EventImportFailed):   "Import failed",
		string(EventRequestChanged): "Request changed",
		string(EventHealthDegraded): "Health issue",
		string(EventHealthRestored): "Health restored",
		string(EventRenamed):        "Renamed",
		string(EventDeleted):        "Deleted",
		string(EventTest):           "Test from sorraa",
		"test.body":                 "This connection (%s) works: the events it was given will arrive here.",
		"quality":                   "Quality",
		"source":                    "Source",
		"reason":                    "Reason",
		"file":                      "File",
		"files":                     "Files",
		"files.deleted":             "deleted",
		"files.kept":                "kept",
		"files.renamed":             "%d files renamed",
		"season":                    "Season %d",
		"healthy":                   "Everything works again.",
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
		Tone:     ToneOther,
		Title:    w[string(EventTest)],
		Body:     fmt.Sprintf(w["test.body"], connection),
	}
}

// NotificationOf makes the message of an event in a language. It names the
// media and its unit, says the release, its quality and where it came from,
// and why when it failed.
func NotificationOf(event DeliveredEvent, language string) NotificationMessage {
	w := messageWordsOf(language)
	message := NotificationMessage{
		EventID:  event.ID,
		Event:    event.Kind,
		At:       event.At,
		Language: languageOf(language),
		Tone:     toneOf(event.Kind),
		Title:    w[string(event.Kind)],
	}
	if subject := subjectOf(event, w); subject != "" {
		message.Title = labelled(message.Language, message.Title, subject)
	}

	if event.Quality != "" {
		message.Fields = append(message.Fields, MessageField{Name: w["quality"], Value: string(event.Quality)})
	}
	if source := sourceOf(event); source != "" {
		message.Fields = append(message.Fields, MessageField{Name: w["source"], Value: source})
	}

	switch event.Kind {
	case EventImported, EventUpgraded:
		message.Body = event.ReleaseName
		if event.Message != "" {
			message.Fields = append(message.Fields, MessageField{Name: w["file"], Value: event.Message})
		}
	case EventDownloadFailed, EventImportFailed:
		message.Body = event.ReleaseName
		if event.Message != "" {
			message.Fields = append(message.Fields, MessageField{Name: w["reason"], Value: event.Message})
		}
	case EventRenamed:
		if match := renamedCount.FindStringSubmatch(event.Message); match != nil {
			count, _ := strconv.Atoi(match[1])
			message.Body = fmt.Sprintf(w["files.renamed"], count)
		} else {
			message.Body = event.Message
		}
	case EventDeleted:
		switch event.Message {
		case DeletedWithFiles:
			message.Fields = append(message.Fields, MessageField{Name: w["files"], Value: w["files.deleted"]})
		case DeletedFilesKept:
			message.Fields = append(message.Fields, MessageField{Name: w["files"], Value: w["files.kept"]})
		}
	case EventHealthRestored:
		message.Body = w["healthy"]
	default:
		message.Body = event.ReleaseName
		if message.Body == "" {
			message.Body = event.Message
		}
	}

	return message
}

func toneOf(kind EventKind) MessageTone {
	switch kind {
	case EventGrabbed:
		return ToneGrab
	case EventImported:
		return ToneImport
	case EventUpgraded:
		return ToneUpgrade
	case EventDownloadFailed, EventImportFailed:
		return ToneFailure
	case EventHealthDegraded, EventHealthRestored:
		return ToneHealth
	default:
		return ToneOther
	}
}

// subjectOf names what an event is about: the media, its year for a film,
// and the season or the episode.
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
		title += fmt.Sprintf(" · S%02dE%02d", event.Season, event.Episode)
	case UnitKindSeason:
		title += " · " + fmt.Sprintf(w["season"], event.Season)
	}

	return title
}

// sourceOf says where a release came from and went to.
func sourceOf(event DeliveredEvent) string {
	switch {
	case event.Indexer != "" && event.DownloadClient != "":
		return event.Indexer + " → " + event.DownloadClient
	case event.Indexer != "":
		return event.Indexer
	default:
		return event.DownloadClient
	}
}
