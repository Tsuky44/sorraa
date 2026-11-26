package api

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Indexers is the port to the indexer use cases.
type Indexers interface {
	List(ctx context.Context) ([]app.IndexerStatus, error)
	Add(ctx context.Context, settings app.IndexerSettings) (app.IndexerStatus, error)
	Replace(ctx context.Context, id int64, settings app.IndexerSettings) (app.IndexerStatus, error)
	Remove(ctx context.Context, id int64) error
	Test(ctx context.Context, id int64) (app.IndexerTest, error)
	// TestSettings tries settings not saved, of the indexer id or of a new
	// one when id is 0.
	TestSettings(ctx context.Context, id int64, settings app.IndexerSettings) (app.IndexerTest, error)
}

func (s *server) ListIndexers(ctx context.Context, _ apigen.ListIndexersRequestObject) (apigen.ListIndexersResponseObject, error) {
	indexers, err := s.Indexers.List(ctx)
	if err != nil {
		return nil, err
	}

	response := apigen.ListIndexers200JSONResponse{Items: make([]apigen.Indexer, 0, len(indexers))}
	for _, indexer := range indexers {
		response.Items = append(response.Items, toIndexer(indexer))
	}

	return response, nil
}

func (s *server) AddIndexer(ctx context.Context, request apigen.AddIndexerRequestObject) (apigen.AddIndexerResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	indexer, err := s.Indexers.Add(ctx, toIndexerSettings(*request.Body))
	if err != nil {
		return nil, err
	}
	location := BasePath + "/indexers/" + strconv.FormatInt(indexer.Indexer.ID, 10)

	return apigen.AddIndexer201JSONResponse{
		Body:    toIndexer(indexer),
		Headers: apigen.AddIndexer201ResponseHeaders{Location: &location},
	}, nil
}

func (s *server) ReplaceIndexer(ctx context.Context, request apigen.ReplaceIndexerRequestObject) (apigen.ReplaceIndexerResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	indexer, err := s.Indexers.Replace(ctx, request.IndexerId, toIndexerSettings(*request.Body))
	if err != nil {
		return nil, err
	}

	return apigen.ReplaceIndexer200JSONResponse(toIndexer(indexer)), nil
}

func (s *server) RemoveIndexer(ctx context.Context, request apigen.RemoveIndexerRequestObject) (apigen.RemoveIndexerResponseObject, error) {
	if err := s.Indexers.Remove(ctx, request.IndexerId); err != nil {
		return nil, err
	}

	return apigen.RemoveIndexer204Response{}, nil
}

func (s *server) TestIndexer(ctx context.Context, request apigen.TestIndexerRequestObject) (apigen.TestIndexerResponseObject, error) {
	var test app.IndexerTest
	var err error
	if request.Body == nil {
		test, err = s.Indexers.Test(ctx, request.IndexerId)
	} else {
		test, err = s.Indexers.TestSettings(ctx, request.IndexerId, toIndexerSettings(*request.Body))
	}
	if err != nil {
		return nil, err
	}

	return apigen.TestIndexer200JSONResponse(toIndexerTest(test)), nil
}

func (s *server) TestIndexerSettings(ctx context.Context, request apigen.TestIndexerSettingsRequestObject) (apigen.TestIndexerSettingsResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	test, err := s.Indexers.TestSettings(ctx, 0, toIndexerSettings(*request.Body))
	if err != nil {
		return nil, err
	}

	return apigen.TestIndexerSettings200JSONResponse(toIndexerTest(test)), nil
}

func toIndexerTest(test app.IndexerTest) apigen.IndexerTest {
	if test.Failure != "" {
		failure := apigen.IndexerFailure(test.Failure)

		return apigen.IndexerTest{Ok: false, Failure: &failure, Detail: &test.Detail}
	}

	return apigen.IndexerTest{
		Ok:          true,
		Server:      optional(test.Caps.Server),
		MovieSearch: &test.Caps.MovieSearch,
		TvSearch:    &test.Caps.TVSearch,
	}
}

func toIndexerSettings(draft apigen.IndexerDraft) app.IndexerSettings {
	settings := app.IndexerSettings{
		Name:     draft.Name,
		Protocol: core.IndexerProtocol(draft.Protocol),
		URL:      draft.Url,
		APIKey:   draft.ApiKey,
		Enabled:  draft.Enabled == nil || *draft.Enabled,
	}
	if draft.Priority != nil {
		settings.Priority = *draft.Priority
		if settings.Priority == 0 {
			// 0 would mean "the default" further down: here it was stated.
			settings.Priority = -1
		}
	}
	if draft.DailyLimit != nil {
		settings.DailyLimit = *draft.DailyLimit
	}
	if draft.MultiLanguages != nil {
		settings.MultiLanguages = *draft.MultiLanguages
	}
	if draft.MinIntervalSeconds != nil {
		settings.MinInterval = time.Duration(*draft.MinIntervalSeconds) * time.Second
		if *draft.MinIntervalSeconds > int(core.MaxIndexerInterval/time.Second) {
			// Out of range whatever the unit, and safe from overflow.
			settings.MinInterval = core.MaxIndexerInterval + time.Second
		}
	}

	return settings
}

// toIndexer never copies the API key, sealed or not: only whether one is
// set.
func toIndexer(status app.IndexerStatus) apigen.Indexer {
	indexer := status.Indexer
	out := apigen.Indexer{
		Id:                 indexer.ID,
		Name:               indexer.Name,
		Protocol:           apigen.IndexerProtocol(indexer.Protocol),
		Url:                indexer.URL,
		HasApiKey:          indexer.APIKey != "",
		Enabled:            indexer.Enabled,
		Priority:           indexer.Priority,
		DailyLimit:         indexer.DailyLimit,
		MinIntervalSeconds: int(indexer.MinInterval / time.Second),
		MultiLanguages:     append([]string{}, indexer.MultiLanguages...),
		Calls:              status.Calls,
	}
	if !status.LimitedUntil.IsZero() {
		out.LimitedUntil = &status.LimitedUntil
	}

	return out
}
