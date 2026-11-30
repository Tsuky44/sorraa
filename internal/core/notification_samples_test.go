package core_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestNotificationSamplesShowEveryToneOfTheLegend(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 11, 27, 20, 30, 0, 0, time.UTC)
	samples := core.NotificationSamples(core.LanguageFrench, at)

	var tones []core.MessageTone
	for _, sample := range samples {
		if tone := sample.Message.Tone; len(tones) == 0 || tones[len(tones)-1] != tone {
			tones = append(tones, tone)
		}
		if sample.Message.Headline == "" || sample.Message.At.IsZero() {
			t.Errorf("%s: headline %q at %v, want both", sample.Message.Tone, sample.Message.Headline, sample.Message.At)
		}
	}
	legend := slices.DeleteFunc(core.MessageTones(), func(tone core.MessageTone) bool { return tone == core.ToneOther })
	if !slices.Equal(tones, legend) {
		t.Fatalf("tones of the samples = %v, want those of the legend in its order %v", tones, legend)
	}

	headlines := map[string]bool{}
	for _, sample := range samples {
		headlines[sample.Message.Headline] = true
	}
	for _, want := range []string{"Demandé", "Release prise", "Amélioration proposée", "Téléchargement · 42 %", "Téléchargé", "Import en cours · 37 %", "Importé", "Disponible", "Amélioré", "Téléchargement échoué"} {
		if !headlines[want] {
			t.Errorf("no sample headed %q in %v", want, headlines)
		}
	}
	grab := samples[1].Message
	if grab.Subject != "Dune : Deuxième partie (2024)" || grab.Release == "" || !strings.Contains(grab.Text(), "Pourquoi : Recherche planifiée") {
		t.Errorf("sample of a grab = %+v, want the film, its release and why it was taken", grab)
	}
	if samples[1].Event.PosterPath == "" {
		t.Error("the sample of a grab has no poster to show")
	}

	english := core.NotificationSamples(core.LanguageEnglish, at)
	if len(english) != len(samples) || english[1].Message.Headline == grab.Headline {
		t.Errorf("English samples = %d, first grab headed %q; want %d in English", len(english), english[1].Message.Headline, len(samples))
	}
}
