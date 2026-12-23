package core

import (
	"fmt"
	"regexp"
	"strings"
)

// FailureReason is why a grab or its import failed, as the sentence its
// message and its event keep: in English, for the history, the logs and the
// API. A sentence with verbs is a format, said with Say. A message told to a
// person says the sentence again in its language (ADR 0053), which is why
// the sentences are written here and not where they are said.
type FailureReason string

// The reasons sorraa gives for a download that failed.
const (
	ReasonFailedByUser  FailureReason = "marked as failed by the user"
	ReasonClientRemoved FailureReason = "its download client was removed"
	ReasonNotListed     FailureReason = "the download client no longer lists this download"
	// ReasonClientState names the client, then the state it reports.
	ReasonClientState FailureReason = "%s reports the state %q"
)

// The reasons sorraa gives for an import that failed, one per ImportFailure
// but for the room, which lacks for the new file or for the one it replaces.
const (
	ReasonMediaGone      FailureReason = "the media is no longer in the library"
	ReasonVersionGone    FailureReason = "the version the release was taken for no longer exists"
	ReasonNoRootFolder   FailureReason = "the version has no root folder: give the media one, then import again"
	ReasonRootFolderGone FailureReason = "the root folder of the version no longer exists"
	ReasonNoDownloadPath FailureReason = "the download client did not say where the download is"
	// ReasonShareUnreachable ends with the error of the share.
	ReasonShareUnreachable FailureReason = "the remote share of the download cannot be opened: %v"
	// ReasonPathNotFound names where sorraa looked, then where the client
	// says the download is.
	ReasonPathNotFound FailureReason = "nothing at %q, where the download client says the download is (%q): " +
		"add a path mapping if sorraa sees that folder under another name"
	ReasonNoMatchingFile FailureReason = "no video of the download is a film or an episode of this media"
	// ReasonNotAnUpgrade names the quality and the format score of the file
	// held, then the file of the download, its quality and its format score
	// (ADR 0057).
	ReasonNotAnUpgrade FailureReason = "the library holds a file (%s, formats %d) that %s (%s, formats %d) is not better than; " +
		"take the release by hand to replace it anyway"
	// ReasonNoRoom names the root folder, then the error (ADR 0058).
	ReasonNoRoom FailureReason = "not enough room in %q, free some space then import again: %v"
	// ReasonReplacedStays names the file replaced, then the error (ADR 0058).
	ReasonReplacedStays FailureReason = "%q, which the download replaces, cannot go to the trash: its disk is full and no disk of the " +
		"root folder has room for it. A root folder spread over several disks counts what they have free together: " +
		"free some space, then import again (%v)"
	// ReasonNotVerified names the file placed.
	ReasonNotVerified FailureReason = "the file placed in the library is not the downloaded one: %s is missing or not whole"
	// ReasonImportError ends with the unexpected error.
	ReasonImportError FailureReason = "the import failed: %v"
)

// Say writes the reason with what its verbs name.
func (r FailureReason) Say(args ...any) string {
	if len(args) == 0 {
		return string(r)
	}

	return fmt.Sprintf(string(r), args...)
}

// reader returns what reads a sentence of the reason back: each verb is
// what it named, a %q with its quotes.
func (r FailureReason) reader() *regexp.Regexp {
	var pattern strings.Builder
	pattern.WriteString(`(?s)^`)
	rest := string(r)
	for {
		at := strings.IndexByte(rest, '%')
		if at < 0 || at+1 >= len(rest) {
			break
		}
		pattern.WriteString(regexp.QuoteMeta(rest[:at]))
		switch rest[at+1] {
		case 'd':
			pattern.WriteString(`(-?\d+)`)
		case 'q':
			pattern.WriteString(`("(?:[^"\\]|\\.)*")`)
		default:
			pattern.WriteString(`(.+?)`)
		}
		rest = rest[at+2:]
	}
	pattern.WriteString(regexp.QuoteMeta(rest) + `$`)

	return regexp.MustCompile(pattern.String())
}

// Said tells whether a sentence is the reason, whatever its verbs name.
func (r FailureReason) Said(sentence string) bool {
	return r.reader().MatchString(sentence)
}

// failureReasonForm is a reason as it is read back and said in French:
// what its verbs named, in the same order.
type failureReasonForm struct {
	read   *regexp.Regexp
	french string
}

// failureReasonForms are the reasons a message says in French.
var failureReasonForms = frenchReasons(map[FailureReason]string{
	ReasonFailedByUser:     "marquée en échec par l’utilisateur",
	ReasonClientRemoved:    "son client de téléchargement a été retiré",
	ReasonNotListed:        "le client de téléchargement ne liste plus ce téléchargement",
	ReasonClientState:      "%s signale l’état %s",
	ReasonMediaGone:        "le média n’est plus dans la bibliothèque",
	ReasonVersionGone:      "la version pour laquelle la release a été prise n’existe plus",
	ReasonNoRootFolder:     "la version n’a pas de dossier racine : donne-en un au média, puis relance l’import",
	ReasonRootFolderGone:   "le dossier racine de la version n’existe plus",
	ReasonNoDownloadPath:   "le client de téléchargement n’a pas dit où est le téléchargement",
	ReasonShareUnreachable: "le partage distant du téléchargement ne s’ouvre pas : %s",
	ReasonPathNotFound: "rien à %s, là où le client de téléchargement dit avoir mis le téléchargement (%s) : " +
		"ajoute une correspondance de chemin si sorraa voit ce dossier sous un autre nom",
	ReasonNoMatchingFile: "aucune vidéo du téléchargement n’est un film ou un épisode de ce média",
	ReasonNotAnUpgrade: "la bibliothèque a un fichier (%s, formats %s) que %s (%s, formats %s) ne dépasse pas ; " +
		"prends la release à la main pour le remplacer quand même",
	ReasonNoRoom: "pas assez de place dans %s, libère de l’espace puis relance l’import : %s",
	ReasonReplacedStays: "%s, que le téléchargement remplace, ne peut pas aller à la corbeille : son disque est plein et aucun disque " +
		"du dossier racine n’a la place. Un dossier racine réparti sur plusieurs disques compte ce qu’ils ont de libre ensemble : " +
		"libère de l’espace, puis relance l’import (%s)",
	ReasonNotVerified: "le fichier rangé dans la bibliothèque n’est pas celui qui a été téléchargé : %s manque ou n’est pas entier",
	ReasonImportError: "l’import a échoué : %s",
})

func frenchReasons(french map[FailureReason]string) []failureReasonForm {
	forms := make([]failureReasonForm, 0, len(french))
	for reason, said := range french {
		forms = append(forms, failureReasonForm{read: reason.reader(), french: said})
	}

	return forms
}

// failureReasonIn says the reason of a failure in the language of a
// message. The sentences sorraa writes are said again in French; the words
// of another, a download client or a system, stay as they are.
func failureReasonIn(language, reason string) string {
	if language != LanguageFrench {
		return reason
	}
	for _, form := range failureReasonForms {
		named := form.read.FindStringSubmatch(reason)
		if named == nil {
			continue
		}
		args := make([]any, 0, len(named)-1)
		for _, name := range named[1:] {
			args = append(args, name)
		}

		if len(args) == 0 {
			return form.french
		}

		return fmt.Sprintf(form.french, args...)
	}

	return reason
}
