package app_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// board is a person's service that keeps its messages as a channel shows
// them: one sent is a new one, one changed is changed in place.
type board struct {
	messages []core.NotificationMessage
	// refuse is the headline of the messages it does not take.
	refuse string
}

func (b *board) Schema() core.NotificationSchema {
	schema := (&liveRecorder{}).Schema()
	schema.Provider = "board"

	return schema
}

func (b *board) Send(ctx context.Context, fields map[string]string, message core.NotificationMessage) error {
	_, err := b.SendLive(ctx, fields, message)

	return err
}

func (b *board) SendLive(_ context.Context, _ map[string]string, message core.NotificationMessage) (string, error) {
	if b.refuse != "" && strings.HasPrefix(message.Headline, b.refuse) {
		return "", core.ErrNotificationDelivery
	}
	b.messages = append(b.messages, message)

	return fmt.Sprint(len(b.messages) - 1), nil
}

func (b *board) Edit(_ context.Context, _ map[string]string, ref string, message core.NotificationMessage) error {
	var index int
	if _, err := fmt.Sscan(ref, &index); err != nil || index >= len(b.messages) {
		return errors.Join(core.ErrNotificationDelivery, core.ErrNotificationMessageGone)
	}
	b.messages[index] = message

	return nil
}

func (b *board) headlines() string {
	lines := make([]string, 0, len(b.messages))
	for _, message := range b.messages {
		lines = append(lines, message.Headline)
	}

	return strings.Join(lines, " | ")
}

// importsRunning says how far the imports it holds are.
type importsRunning map[int64]core.ImportRun

func (i importsRunning) Importing() []int64 { return nil }

func (i importsRunning) ImportRun(id int64) (core.ImportRun, bool) {
	run, running := i[id]

	return run, running
}

// phases is a grab of a film on a connection that follows grabs. The film
// was asked for five minutes before its release was taken.
type phases struct {
	notificationFixture
	board   *board
	running importsRunning
	media   core.Media
	grab    core.Grab
	request int64
}

func newPhases(t *testing.T, events ...core.EventKind) *phases {
	t.Helper()
	ctx := context.Background()
	p := &phases{board: &board{}, running: importsRunning{}}
	p.notificationFixture = newNotifications(t, p.board)
	p.notifications.WithImports(p.running)
	if _, err := p.notifications.Add(ctx, app.NotificationSettings{Name: "salon", Provider: "board", Enabled: true, Events: events}); err != nil {
		t.Fatal(err)
	}
	view, _, err := p.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Vico"})
	if err != nil {
		t.Fatal(err)
	}
	p.request = view.ID
	if p.media, err = p.db.Media(ctx, view.MediaID); err != nil {
		t.Fatal(err)
	}
	p.deliver(ctx, t)
	p.board.messages = nil
	p.after(5 * time.Minute)
	p.grab, err = p.db.CreateGrab(ctx, core.Grab{
		MediaID: p.media.ID, UnitID: p.media.Units[0].ID, VersionID: p.media.Versions[0].ID, IndexerID: 1, Indexer: "ALPHA", DownloadClientID: 1,
		DownloadClient: "qBittorrent", ReleaseName: "The.Matrix.1999.1080p", Protocol: core.DownloadTorrent, DownloadID: "aaaa",
		Status: core.GrabSent, Size: 4 << 30, GrabbedAt: *p.clock,
	})
	if err != nil {
		t.Fatal(err)
	}

	return p
}

func (p *phases) tell(t *testing.T, kind core.EventKind, message string) {
	t.Helper()
	event := p.grab.Event(kind, message, *p.clock)
	event.Quality = core.QualityBluray1080p
	p.note(context.Background(), t, event)
}

func (p *phases) served(t *testing.T) {
	t.Helper()
	p.note(context.Background(), t, core.Event{
		MediaID: p.media.ID, Kind: core.EventRequestChanged, Message: core.RequestChangeMessage(p.request, core.RequestAvailable), RequestID: p.request, At: *p.clock,
	})
}

func (p *phases) status(t *testing.T, status core.GrabStatus) {
	t.Helper()
	p.grab.Status, p.grab.Progress, p.grab.Left, p.grab.UpdatedAt = status, 1, 0, *p.clock
	if err := p.db.UpdateGrabState(context.Background(), p.grab); err != nil {
		t.Fatal(err)
	}
}

func (p *phases) after(d time.Duration) { *p.clock = p.clock.Add(d) }

// want delivers, then checks the headlines of the channel.
func (p *phases) want(t *testing.T, headlines ...string) {
	t.Helper()
	p.deliver(context.Background(), t)
	if got := p.board.headlines(); got != strings.Join(headlines, " | ") {
		t.Fatalf("channel = %s\nwant %s", got, strings.Join(headlines, " | "))
	}
}

// copying has the import of the grab at a share of its 4 GiB.
func (p *phases) copying(percent int64) {
	p.running[p.grab.ID] = core.ImportRun{
		ImportProgress: core.ImportProgress{Files: 1, Bytes: 4 << 30, BytesDone: ((4<<30)*percent + 99) / 100},
		Step:           core.ImportCopying, Speed: 24 << 20, ETA: time.Minute,
	}
}

func TestAGrabIsThreeMessages(t *testing.T) {
	t.Parallel()
	p := newPhases(t)

	p.tell(t, core.EventGrabbed, "")
	p.want(t, "Release prise")
	p.after(12*time.Minute + 5*time.Second)
	p.status(t, core.GrabCompleted)
	p.want(t, "En attente d'import")
	if waiting := p.board.messages[0]; !containsField(waiting.Fields, "Temps mis", "12 min 05 s") {
		t.Errorf("first message = %+v, want the time the download took", waiting)
	}

	// Days later, the import begins: a new message, the first left at what
	// it was.
	p.after(50 * time.Hour)
	p.copying(0)
	p.tell(t, core.EventImportStarted, "")
	p.want(t, "Téléchargé", "Import en cours")
	if first := p.board.messages[0]; !strings.HasSuffix(first.Progress, "téléchargé") || first.Tone != core.ToneImport ||
		!containsField(first.Fields, "Temps mis", "12 min 05 s") {
		t.Errorf("first message = %+v, want it left downloaded, with the time it took", first)
	}
	p.after(time.Minute)
	p.copying(42)
	p.want(t, "Téléchargé", "Import en cours · 42 %")
	if progress := p.board.messages[1].Progress; progress != "████░░░░░░ · 1,7 Go / 4,0 Go · 24 Mo/s · 1 min restantes" {
		t.Errorf("progress = %q", progress)
	}

	// Imported: the message of the import ends, and a third is sent.
	p.after(time.Minute)
	delete(p.running, p.grab.ID)
	p.tell(t, core.EventImported, "The Matrix (1999)/The Matrix (1999).mkv")
	p.status(t, core.GrabImported)
	p.want(t, "Téléchargé", "Importé", "Disponible")
	if ended := p.board.messages[1]; !containsField(ended.Fields, "Temps mis", "2 min 00 s") || ended.Progress != "" {
		t.Errorf("import = %+v, want the time it took", ended)
	}
	if third := p.board.messages[2]; third.Body != "C'est dans la bibliothèque, prêt à regarder." || third.Tone != core.ToneAvailable ||
		!containsField(third.Fields, "Disponible en", "50 h 19 min") {
		t.Errorf("third message = %+v, want the time from the request to the library", third)
	}

	// The request it serves is said in it, once, the time kept.
	p.after(time.Minute)
	p.served(t)
	p.want(t, "Téléchargé", "Importé", "Disponible")
	if third := p.board.messages[2]; !strings.HasPrefix(third.Body, "La demande de Vico est satisfaite") ||
		!containsField(third.Fields, "Disponible en", "50 h 19 min") {
		t.Errorf("third message = %+v, want who asked for it, and the same time", third)
	}

	p.after(core.LiveAvailableFor + time.Minute)
	p.want(t, "Téléchargé", "Importé", "Disponible")
	if followed, err := p.db.LiveMessages(context.Background(), 1); err != nil || len(followed) != 0 {
		t.Errorf("followed = %+v, %v; want none once it is over", followed, err)
	}
}

// racingStore runs ended once, the next time a grab is read: an import that
// records its file and ends between the moment a pass read the history and
// the moment it looks at the grab.
type racingStore struct {
	app.NotificationStore
	ended func()
}

func (s *racingStore) Grab(ctx context.Context, id int64) (core.Grab, error) {
	if ended := s.ended; ended != nil {
		s.ended = nil
		ended()
	}

	return s.NotificationStore.Grab(ctx, id)
}

func TestAnImportThatEndsDuringAPassIsToldInItsMessage(t *testing.T) {
	t.Parallel()
	p := newPhases(t)
	racing := &racingStore{NotificationStore: p.db}
	p.notifications = app.NewNotifications(
		racing, p.webhooks, p.box, "https://image.tmdb.org/t/p", func() time.Time { return *p.clock },
		slog.New(slog.NewTextHandler(io.Discard, nil)), p.board,
	).WithImports(p.running)

	p.tell(t, core.EventGrabbed, "")
	p.status(t, core.GrabCompleted)
	p.copying(0)
	p.tell(t, core.EventImportStarted, "")
	p.want(t, "Téléchargé", "Import en cours")

	p.after(time.Minute)
	racing.ended = func() {
		delete(p.running, p.grab.ID)
		p.tell(t, core.EventImported, "The Matrix (1999)/The Matrix (1999).mkv")
		p.status(t, core.GrabImported)
	}
	p.want(t, "Téléchargé", "Import en cours")
	p.after(10 * time.Second)
	p.want(t, "Téléchargé", "Importé", "Disponible")
	if ended := p.board.messages[1]; !containsField(ended.Fields, "Fichier", "The Matrix (1999).mkv") {
		t.Errorf("import = %+v, want the file it placed", ended)
	}
	p.want(t, "Téléchargé", "Importé", "Disponible")
}

// An import told once its title was said available, as after a restart, is
// not told again on its own.
func TestAnImportToldAfterItsTitleIsAvailableIsNotToldAgain(t *testing.T) {
	t.Parallel()
	p := newPhases(t)
	p.tell(t, core.EventGrabbed, "")
	p.status(t, core.GrabCompleted)
	p.copying(0)
	p.tell(t, core.EventImportStarted, "")
	p.want(t, "Téléchargé", "Import en cours")
	delete(p.running, p.grab.ID)
	p.status(t, core.GrabImported)
	p.want(t, "Téléchargé", "Importé", "Disponible")

	p.tell(t, core.EventImported, "The Matrix (1999)/The Matrix (1999).mkv")
	p.want(t, "Téléchargé", "Importé", "Disponible")
}

func TestARequestServedWhileItsImportEndsIsSaidOnce(t *testing.T) {
	t.Parallel()
	p := newPhases(t)
	p.tell(t, core.EventGrabbed, "")
	p.status(t, core.GrabCompleted)
	p.copying(90)
	p.tell(t, core.EventImportStarted, "")
	p.tell(t, core.EventImported, "a.mkv")
	p.served(t)
	p.want(t, "Téléchargé", "Import en cours · 90 %")

	delete(p.running, p.grab.ID)
	p.status(t, core.GrabImported)
	// Discord does not take the third message at once: it is sent later,
	// and nothing else is.
	p.board.refuse = "Disponible"
	p.want(t, "Téléchargé", "Importé")
	p.board.refuse = ""
	p.want(t, "Téléchargé", "Importé", "Disponible")
	if third := p.board.messages[2]; !strings.HasPrefix(third.Body, "La demande de Vico est satisfaite") {
		t.Errorf("third message = %q, want who asked for it", third.Body)
	}
}

func TestARequestServedLongAfterIsItsOwnMessage(t *testing.T) {
	t.Parallel()
	p := newPhases(t)
	p.status(t, core.GrabImported)
	p.tell(t, core.EventImportStarted, "")
	p.tell(t, core.EventImported, "a.mkv")
	p.want(t, "Importé", "Disponible")
	p.after(core.LiveAvailableFor + time.Minute)
	p.served(t)
	p.want(t, "Importé", "Disponible", "Disponible")
}

func TestAnImportShorterThanAPassIsStillToldInFull(t *testing.T) {
	t.Parallel()
	p := newPhases(t)
	p.tell(t, core.EventGrabbed, "")
	p.want(t, "Release prise")
	p.tell(t, core.EventImportStarted, "")
	p.tell(t, core.EventImported, "The Matrix (1999)/The Matrix (1999).mkv")
	p.status(t, core.GrabImported)
	p.want(t, "Téléchargé", "Importé", "Disponible")
	if ended := p.board.messages[1]; !containsField(ended.Fields, "Fichier", "The Matrix (1999).mkv") {
		t.Errorf("import = %+v, want its file", ended)
	}
}

func TestAGrabNoLongerFollowedHasItsImportToldOnce(t *testing.T) {
	t.Parallel()
	p := newPhases(t)
	// Ten episodes of a pack nobody follows any more: one message, not ten.
	p.status(t, core.GrabCompleted)
	p.copying(10)
	p.tell(t, core.EventImportStarted, "")
	for episode := range 10 {
		p.tell(t, core.EventImported, fmt.Sprintf("E%02d.mkv", episode+1))
	}
	p.want(t, "Import en cours · 10 %")
	delete(p.running, p.grab.ID)
	p.status(t, core.GrabImported)
	p.want(t, "Importé", "Disponible")
	if !containsField(p.board.messages[0].Fields, "Fichiers", "10 fichiers importés") {
		t.Errorf("import = %+v", p.board.messages[0])
	}
}

func TestTheTimeOfADownloadIsNotThatOfItsImport(t *testing.T) {
	t.Parallel()
	p := newPhases(t)
	p.tell(t, core.EventGrabbed, "")
	p.want(t, "Release prise")
	// Downloaded, its import fails and is relaunched an hour later, all of it
	// before the message is looked at again.
	p.after(4 * time.Minute)
	p.status(t, core.GrabCompleted)
	p.after(time.Hour)
	p.status(t, core.GrabImportFailed)
	p.status(t, core.GrabCompleted)
	p.after(time.Hour)
	p.tell(t, core.EventImportStarted, "")
	p.tell(t, core.EventImported, "a.mkv")
	p.status(t, core.GrabImported)
	p.want(t, "Téléchargé", "Importé", "Disponible")
	if first := p.board.messages[0]; !containsField(first.Fields, "Temps mis", "4 min 00 s") {
		t.Errorf("first message = %+v, want the time of the download alone", first)
	}
}

// imported has the grab downloaded and imported in the two minutes after it
// was taken, as an event of the kind says.
func (p *phases) imported(t *testing.T, kind core.EventKind) {
	t.Helper()
	p.after(2 * time.Minute)
	p.tell(t, core.EventImportStarted, "")
	p.tell(t, kind, "a.mkv")
	p.status(t, core.GrabImported)
}

func TestTheTimeOfAnUpgradeIsThatOfItsRelease(t *testing.T) {
	t.Parallel()
	p := newPhases(t)
	p.imported(t, core.EventUpgraded)
	p.want(t, "Importé", "Disponible")
	if last := p.board.messages[1]; !containsField(last.Fields, "Disponible en", "2 min 00 s") {
		t.Errorf("message = %+v, want the time from the grab to the library", last)
	}
}

// A film asked for long ago, served, then lost and taken again: nobody
// waited for it since it was asked for.
func TestTheTimeOfARequestServedBeforeIsThatOfItsRelease(t *testing.T) {
	t.Parallel()
	p := newPhases(t)
	p.served(t)
	p.want(t, "Disponible")
	p.imported(t, core.EventImported)
	p.served(t)
	p.want(t, "Disponible", "Importé", "Disponible")
	if last := p.board.messages[2]; !containsField(last.Fields, "Disponible en", "2 min 00 s") {
		t.Errorf("message = %+v, want the time from the grab to the library", last)
	}
}

func TestATitleNobodyAskedForIsTimedFromItsRelease(t *testing.T) {
	t.Parallel()
	p := newPhases(t)
	if err := p.db.DeleteRequest(context.Background(), p.request); err != nil {
		t.Fatal(err)
	}
	p.imported(t, core.EventImported)
	p.want(t, "Importé", "Disponible")
	if last := p.board.messages[1]; !containsField(last.Fields, "Disponible en", "2 min 00 s") {
		t.Errorf("message = %+v, want the time from the grab to the library", last)
	}
}

func TestAnImportThatFailsThenIsRelaunched(t *testing.T) {
	t.Parallel()
	p := newPhases(t)
	p.status(t, core.GrabCompleted)
	p.copying(50)
	p.tell(t, core.EventImportStarted, "")
	p.served(t)
	p.want(t, "Import en cours · 50 %")

	delete(p.running, p.grab.ID)
	p.status(t, core.GrabImportFailed)
	p.tell(t, core.EventImportFailed, "no room")
	// The request kept for the third message is told, since there is none.
	p.want(t, "Import échoué", "Disponible")

	// Relaunched, the message of the failure stays, and the import has a new
	// one once it places files.
	p.copying(0)
	p.want(t, "Import échoué", "Disponible")
	p.tell(t, core.EventImportStarted, "")
	p.want(t, "Import échoué", "Disponible", "Import en cours")

	// Stopped by a restart, it goes on in the same message.
	delete(p.running, p.grab.ID)
	p.status(t, core.GrabCompleted)
	p.want(t, "Import échoué", "Disponible", "En attente d'import")
	p.copying(60)
	p.tell(t, core.EventImportStarted, "")
	p.want(t, "Import échoué", "Disponible", "Import en cours · 60 %")
}

// A download that holds nothing better than the library is not a failure: its
// message says so and is over, and the request kept for it is told (ADR 0084).
func TestAnImportThatBringsNothingBetter(t *testing.T) {
	t.Parallel()
	p := newPhases(t)
	p.status(t, core.GrabCompleted)
	p.copying(50)
	p.tell(t, core.EventImportStarted, "")
	p.served(t)
	delete(p.running, p.grab.ID)
	p.status(t, core.GrabUnneeded)
	p.tell(t, core.EventImportFailed, "as good is held")
	p.want(t, "Rien de mieux dans ce téléchargement", "Disponible")

	// Asked for again, its import has a message of its own.
	p.copying(0)
	p.status(t, core.GrabCompleted)
	p.tell(t, core.EventImportStarted, "")
	p.want(t, "Rien de mieux dans ce téléchargement", "Disponible", "Import en cours")
}

func TestAnImportIsToldToWhoWantsImports(t *testing.T) {
	t.Parallel()
	p := newPhases(t, core.EventGrabbed)
	p.tell(t, core.EventGrabbed, "")
	p.status(t, core.GrabCompleted)
	p.copying(50)
	p.tell(t, core.EventImportStarted, "")
	p.want(t, "En attente d'import")

	q := newPhases(t, core.EventImported)
	q.status(t, core.GrabCompleted)
	q.copying(50)
	q.tell(t, core.EventImportStarted, "")
	q.want(t, "Import en cours · 50 %")
}
