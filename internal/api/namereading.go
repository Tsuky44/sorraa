package api

import (
	"context"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
)

// NameReader is the port to reading again the names of the files the
// library holds (ADR 0044).
type NameReader interface {
	ReadNames(ctx context.Context) (app.NameReading, error)
}

func (s *server) ReadLibraryNames(ctx context.Context, _ apigen.ReadLibraryNamesRequestObject) (apigen.ReadLibraryNamesResponseObject, error) {
	reading, err := s.Names.ReadNames(ctx)
	if err != nil {
		return nil, err
	}

	return apigen.ReadLibraryNames200JSONResponse{Read: reading.Read, Changed: reading.Changed, Probed: reading.Probed}, nil
}
