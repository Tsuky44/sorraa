package api

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// RemoteShares is the port to the remote share use cases.
type RemoteShares interface {
	List(ctx context.Context) ([]core.RemoteShare, error)
	Add(ctx context.Context, settings app.RemoteShareSettings) (core.RemoteShare, error)
	Replace(ctx context.Context, id int64, settings app.RemoteShareSettings) (core.RemoteShare, error)
	Remove(ctx context.Context, id int64) error
	Test(ctx context.Context, id int64) (app.RemoteShareTest, error)
	// TestSettings tries settings not saved, of the share id or of a new
	// one when id is 0.
	TestSettings(ctx context.Context, id int64, settings app.RemoteShareSettings) (app.RemoteShareTest, error)
}

func (s *server) ListRemoteShares(ctx context.Context, _ apigen.ListRemoteSharesRequestObject) (apigen.ListRemoteSharesResponseObject, error) {
	shares, err := s.RemoteShares.List(ctx)
	if err != nil {
		return nil, err
	}

	response := apigen.ListRemoteShares200JSONResponse{Items: make([]apigen.RemoteShare, 0, len(shares))}
	for _, share := range shares {
		response.Items = append(response.Items, toRemoteShare(share))
	}

	return response, nil
}

func (s *server) AddRemoteShare(ctx context.Context, request apigen.AddRemoteShareRequestObject) (apigen.AddRemoteShareResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	share, err := s.RemoteShares.Add(ctx, toRemoteShareSettings(*request.Body))
	if err != nil {
		return nil, err
	}
	location := BasePath + "/remote-shares/" + strconv.FormatInt(share.ID, 10)

	return apigen.AddRemoteShare201JSONResponse{
		Body:    toRemoteShare(share),
		Headers: apigen.AddRemoteShare201ResponseHeaders{Location: &location},
	}, nil
}

func (s *server) ReplaceRemoteShare(ctx context.Context, request apigen.ReplaceRemoteShareRequestObject) (apigen.ReplaceRemoteShareResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	share, err := s.RemoteShares.Replace(ctx, request.RemoteShareId, toRemoteShareSettings(*request.Body))
	if err != nil {
		return nil, err
	}

	return apigen.ReplaceRemoteShare200JSONResponse(toRemoteShare(share)), nil
}

func (s *server) RemoveRemoteShare(ctx context.Context, request apigen.RemoveRemoteShareRequestObject) (apigen.RemoveRemoteShareResponseObject, error) {
	if err := s.RemoteShares.Remove(ctx, request.RemoteShareId); err != nil {
		return nil, err
	}

	return apigen.RemoveRemoteShare204Response{}, nil
}

func (s *server) TestRemoteShare(ctx context.Context, request apigen.TestRemoteShareRequestObject) (apigen.TestRemoteShareResponseObject, error) {
	var test app.RemoteShareTest
	var err error
	if request.Body == nil {
		test, err = s.RemoteShares.Test(ctx, request.RemoteShareId)
	} else {
		test, err = s.RemoteShares.TestSettings(ctx, request.RemoteShareId, toRemoteShareSettings(*request.Body))
	}
	if err != nil {
		return nil, err
	}

	return apigen.TestRemoteShare200JSONResponse(toRemoteShareTest(test)), nil
}

func (s *server) TestRemoteShareSettings(ctx context.Context, request apigen.TestRemoteShareSettingsRequestObject) (apigen.TestRemoteShareSettingsResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	test, err := s.RemoteShares.TestSettings(ctx, 0, toRemoteShareSettings(*request.Body))
	if err != nil {
		return nil, err
	}

	return apigen.TestRemoteShareSettings200JSONResponse(toRemoteShareTest(test)), nil
}

func toRemoteShareTest(test app.RemoteShareTest) apigen.RemoteShareTest {
	if test.Failure != "" {
		failure := apigen.RemoteShareFailure(test.Failure)

		return apigen.RemoteShareTest{Ok: false, Failure: &failure, Detail: &test.Detail}
	}

	return apigen.RemoteShareTest{Ok: true, HostKey: optional(test.HostKey)}
}

func toRemoteShareSettings(draft apigen.RemoteShareDraft) app.RemoteShareSettings {
	settings := app.RemoteShareSettings{
		Name: draft.Name, Protocol: core.RemoteShareProtocol(draft.Protocol), Host: draft.Host, Password: draft.Password,
	}
	if draft.Port != nil {
		settings.Port = *draft.Port
	}
	if draft.Username != nil {
		settings.Username = *draft.Username
	}
	if draft.Share != nil {
		settings.Share = *draft.Share
	}

	return settings
}

// toRemoteShare never copies the password, sealed or not: only whether one
// is set.
func toRemoteShare(share core.RemoteShare) apigen.RemoteShare {
	return apigen.RemoteShare{
		Id: share.ID, Name: share.Name, Protocol: apigen.RemoteShareProtocol(share.Protocol), Host: share.Host, Port: share.Port,
		Username: share.Username, HasPassword: share.Password != "", Share: share.Share, HostKey: share.HostKey,
	}
}
