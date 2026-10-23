package api

import (
	"context"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// HubLinks is the port to the use cases of the link to OnyxHub.
type HubLinks interface {
	Status(ctx context.Context) (app.HubStatus, error)
	Set(ctx context.Context, address, key string) (app.HubStatus, error)
	Clear(ctx context.Context) error
	Test(ctx context.Context) (app.HubTest, error)
}

func (s *server) GetHubLink(ctx context.Context, _ apigen.GetHubLinkRequestObject) (apigen.GetHubLinkResponseObject, error) {
	status, err := s.HubLinks.Status(ctx)
	if err != nil {
		return nil, err
	}

	return apigen.GetHubLink200JSONResponse(toHubLink(status)), nil
}

func (s *server) SetHubLink(ctx context.Context, request apigen.SetHubLinkRequestObject) (apigen.SetHubLinkResponseObject, error) {
	if request.Body == nil || request.Body.Key == nil {
		return nil, fmt.Errorf("%w: no body, or no key", core.ErrInvalid)
	}

	status, err := s.HubLinks.Set(ctx, request.Body.Url, *request.Body.Key)
	if err != nil {
		return nil, err
	}

	return apigen.SetHubLink200JSONResponse(toHubLink(status)), nil
}

func (s *server) ClearHubLink(ctx context.Context, _ apigen.ClearHubLinkRequestObject) (apigen.ClearHubLinkResponseObject, error) {
	if err := s.HubLinks.Clear(ctx); err != nil {
		return nil, err
	}

	return apigen.ClearHubLink204Response{}, nil
}

func (s *server) TestHubLink(ctx context.Context, _ apigen.TestHubLinkRequestObject) (apigen.TestHubLinkResponseObject, error) {
	outcome, err := s.HubLinks.Test(ctx)
	if err != nil {
		return nil, err
	}
	response := apigen.TestHubLink200JSONResponse{Ok: outcome.OK}
	if outcome.Detail != "" {
		detail := outcome.Detail
		response.Detail = &detail
	}

	return response, nil
}

// toHubLink never copies the key, sealed or not.
func toHubLink(status app.HubStatus) apigen.HubLink {
	out := apigen.HubLink{Linked: status.Linked}
	if status.URL != "" {
		address := status.URL
		out.Url = &address
	}
	if status.LastError != "" {
		lastError := status.LastError
		out.LastError = &lastError
	}

	return out
}
