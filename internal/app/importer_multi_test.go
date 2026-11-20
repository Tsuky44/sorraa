package app_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// A file whose tracks cannot be probed keeps what the MULTi of its release
// held at the indexer it came from (ADR 0032).
func TestAnImportKeepsWhatTheMultiOfItsIndexerHolds(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		multi []string
		want  []string
	}{
		"a French tracker":             {[]string{"fr"}, []string{"fr", "multi"}},
		"an indexer guaranteeing none": {nil, []string{"multi"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()

			f := newImporter(t)
			indexer, err := core.NewIndexer(core.IndexerDraft{Name: "Tracker", Protocol: core.IndexerTorznab, URL: "http://prowlarr:9696/1", MultiLanguages: tt.multi})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.db.CreateIndexer(ctx, indexer); err != nil {
				t.Fatal(err)
			}
			f.importer.WithIndexers(f.db)
			film := f.media(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)})

			const release = "The.Matrix.1999.MULTi.1080p.BluRay.x264-GRP"
			f.download(t, release+".mkv", 5000)
			grab := f.completed(t, film, film.Units[0].ID, release, "/remote/"+release+".mkv")
			if _, err := f.importer.Import(ctx, grab.ID); err != nil {
				t.Fatalf("Import() error = %v", err)
			}

			held, err := f.db.Media(ctx, film.ID)
			if err != nil || len(held.Files) != 1 || !reflect.DeepEqual(held.Files[0].Languages, tt.want) {
				t.Errorf("the version holds %+v, %v; want a file in %v", held.Files, err, tt.want)
			}
		})
	}
}
