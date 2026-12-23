package core_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestADownloadWithNothingBetterIsNotToldAsAFailure(t *testing.T) {
	t.Parallel()

	held := core.ReasonNotAnUpgrade.Say(core.QualityBluray1080p, 0, "S01E05.mkv", core.QualityWebDL1080p, 0)
	for reason, want := range map[string]string{
		held:                            "Nothing better in this download",
		core.ReasonNoMatchingFile.Say(): "Import failed",
	} {
		message := core.NotificationOf(core.DeliveredEvent{Event: core.Event{Kind: core.EventImportFailed, Message: reason}}, "en")
		if message.Headline != want || (message.Tone == core.ToneFailure) != (reason != held) {
			t.Errorf("message = %q, %s; want %q", message.Headline, message.Tone, want)
		}
	}
}

func TestAFailureSaysItsReasonInTheLanguageOfTheMessage(t *testing.T) {
	full := errors.New("no space left on device")

	cases := []struct {
		name   string
		reason string
		french string
	}{
		{
			name: "not better than the file held",
			reason: core.ReasonNotAnUpgrade.Say(
				core.QualityRemux1080p, 500, "Monsieur.Aznavour.2024.VOF.1080p.BluRay.Remux.TrueHD.Atmos.7.1.AVC-SpK79.mkv", core.QualityRemux1080p, 500),
			french: "la bibliothèque a un fichier (remux-1080p, formats 500) que " +
				"Monsieur.Aznavour.2024.VOF.1080p.BluRay.Remux.TrueHD.Atmos.7.1.AVC-SpK79.mkv (remux-1080p, formats 500) ne dépasse pas ; " +
				"prends la release à la main pour le remplacer quand même",
		},
		{
			name:   "a file with brackets and a negative score",
			reason: core.ReasonNotAnUpgrade.Say(core.QualityBluray1080p, 1200, "Dune (2021) that film (cut).mkv", core.QualityWebDL720p, -50),
			french: "la bibliothèque a un fichier (bluray-1080p, formats 1200) que Dune (2021) that film (cut).mkv (webdl-720p, formats -50) " +
				"ne dépasse pas ; prends la release à la main pour le remplacer quand même",
		},
		{name: "media gone", reason: core.ReasonMediaGone.Say(), french: "le média n’est plus dans la bibliothèque"},
		{
			name: "version gone", reason: core.ReasonVersionGone.Say(),
			french: "la version pour laquelle la release a été prise n’existe plus",
		},
		{
			name: "no root folder", reason: core.ReasonNoRootFolder.Say(),
			french: "la version n’a pas de dossier racine : donne-en un au média, puis relance l’import",
		},
		{name: "root folder gone", reason: core.ReasonRootFolderGone.Say(), french: "le dossier racine de la version n’existe plus"},
		{
			name: "no download path", reason: core.ReasonNoDownloadPath.Say(),
			french: "le client de téléchargement n’a pas dit où est le téléchargement",
		},
		{
			name: "share unreachable", reason: core.ReasonShareUnreachable.Say(errors.New("dial tcp: timeout")),
			french: "le partage distant du téléchargement ne s’ouvre pas : dial tcp: timeout",
		},
		{
			name: "path not found", reason: core.ReasonPathNotFound.Say("/data/Film (2024)", "/downloads/Film (2024)"),
			french: `rien à "/data/Film (2024)", là où le client de téléchargement dit avoir mis le téléchargement ("/downloads/Film (2024)") : ` +
				"ajoute une correspondance de chemin si sorraa voit ce dossier sous un autre nom",
		},
		{
			name: "no matching file", reason: core.ReasonNoMatchingFile.Say(),
			french: "aucune vidéo du téléchargement n’est un film ou un épisode de ce média",
		},
		{
			name: "no room", reason: core.ReasonNoRoom.Say("/media/Films", full),
			french: `pas assez de place dans "/media/Films", libère de l’espace puis relance l’import : no space left on device`,
		},
		{
			name: "replaced file stays", reason: core.ReasonReplacedStays.Say("Film (2024).mkv", full),
			french: `"Film (2024).mkv", que le téléchargement remplace, ne peut pas aller à la corbeille : son disque est plein et aucun disque ` +
				"du dossier racine n’a la place. Un dossier racine réparti sur plusieurs disques compte ce qu’ils ont de libre ensemble : " +
				"libère de l’espace, puis relance l’import (no space left on device)",
		},
		{
			name: "not verified", reason: core.ReasonNotVerified.Say("Film (2024)/Film (2024).mkv"),
			french: "le fichier rangé dans la bibliothèque n’est pas celui qui a été téléchargé : Film (2024)/Film (2024).mkv manque ou n’est pas entier",
		},
		{
			name: "unexpected error", reason: core.ReasonImportError.Say(errors.New("read /data: input/output error")),
			french: "l’import a échoué : read /data: input/output error",
		},
		{name: "given up", reason: core.ReasonFailedByUser.Say(), french: "marquée en échec par l’utilisateur"},
		{name: "client removed", reason: core.ReasonClientRemoved.Say(), french: "son client de téléchargement a été retiré"},
		{name: "not listed", reason: core.ReasonNotListed.Say(), french: "le client de téléchargement ne liste plus ce téléchargement"},
		{
			name: "state of the client", reason: core.ReasonClientState.Say("qBittorrent", "missingFiles"),
			french: `qBittorrent signale l’état "missingFiles"`,
		},
		{name: "words of another", reason: "Tracker returned: torrent not registered", french: "Tracker returned: torrent not registered"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			event := core.DeliveredEvent{Event: core.Event{Kind: core.EventImportFailed, Message: tc.reason}}
			if got := core.NotificationOf(event, "fr").Fields; !slices.Contains(got, core.MessageField{Name: "Raison", Value: tc.french}) {
				t.Errorf("in French, fields = %q; want the reason %q", got, tc.french)
			}
			if got := core.NotificationOf(event, "en").Fields; !slices.Contains(got, core.MessageField{Name: "Reason", Value: tc.reason}) {
				t.Errorf("in English, fields = %q; want the reason as it was written, %q", got, tc.reason)
			}

			// The message that follows the grab says it the same way, from
			// the event folded into it or from the grab itself.
			state := core.GrabProgress{Status: core.GrabImportFailed, Progress: 1, Reason: tc.reason}
			for _, live := range []core.LiveMessage{{GrabID: 466, Reason: tc.reason}, {GrabID: 466}} {
				got := core.LiveNotification(daredevilGrab(), live, state, "fr").Fields
				if !slices.Contains(got, core.MessageField{Name: "Raison", Value: tc.french}) {
					t.Errorf("followed, fields = %q; want the reason %q", got, tc.french)
				}
			}
		})
	}
}
