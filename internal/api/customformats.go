package api

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// CustomFormats is the port to the custom format use cases.
type CustomFormats interface {
	List(ctx context.Context) ([]core.CustomFormat, error)
	Add(ctx context.Context, draft app.CustomFormatDraft) (core.CustomFormat, error)
	Replace(ctx context.Context, id int64, draft app.CustomFormatDraft) (core.CustomFormat, error)
	Remove(ctx context.Context, id int64) error
}

func (s *server) ListCustomFormats(ctx context.Context, _ apigen.ListCustomFormatsRequestObject) (apigen.ListCustomFormatsResponseObject, error) {
	formats, err := s.CustomFormats.List(ctx)
	if err != nil {
		return nil, err
	}

	response := apigen.ListCustomFormats200JSONResponse{Items: make([]apigen.CustomFormat, 0, len(formats))}
	for _, format := range formats {
		response.Items = append(response.Items, toCustomFormat(format))
	}

	return response, nil
}

func (s *server) AddCustomFormat(ctx context.Context, request apigen.AddCustomFormatRequestObject) (apigen.AddCustomFormatResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	format, err := s.CustomFormats.Add(ctx, toFormatDraft(*request.Body))
	if err != nil {
		return nil, err
	}
	location := BasePath + "/custom-formats/" + strconv.FormatInt(format.ID, 10)

	return apigen.AddCustomFormat201JSONResponse{
		Body:    toCustomFormat(format),
		Headers: apigen.AddCustomFormat201ResponseHeaders{Location: &location},
	}, nil
}

func (s *server) ReplaceCustomFormat(ctx context.Context, request apigen.ReplaceCustomFormatRequestObject) (apigen.ReplaceCustomFormatResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	format, err := s.CustomFormats.Replace(ctx, request.CustomFormatId, toFormatDraft(*request.Body))
	if err != nil {
		return nil, err
	}

	return apigen.ReplaceCustomFormat200JSONResponse(toCustomFormat(format)), nil
}

func (s *server) RemoveCustomFormat(ctx context.Context, request apigen.RemoveCustomFormatRequestObject) (apigen.RemoveCustomFormatResponseObject, error) {
	if err := s.CustomFormats.Remove(ctx, request.CustomFormatId); err != nil {
		return nil, err
	}

	return apigen.RemoveCustomFormat204Response{}, nil
}

func toFormatDraft(body apigen.CustomFormatDraft) app.CustomFormatDraft {
	return app.CustomFormatDraft{
		Name: body.Name, Conditions: toConditions(body.Conditions), InFilename: body.InFilename != nil && *body.InFilename,
	}
}

func toConditions(conditions []apigen.Condition) []core.Condition {
	out := make([]core.Condition, 0, len(conditions))
	for _, condition := range conditions {
		out = append(out, core.Condition{
			Kind:     core.ConditionKind(condition.Kind),
			Value:    condition.Value,
			Negate:   condition.Negate != nil && *condition.Negate,
			Required: condition.Required != nil && *condition.Required,
		})
	}

	return out
}

func toCustomFormat(format core.CustomFormat) apigen.CustomFormat {
	out := apigen.CustomFormat{
		Id: format.ID, Name: format.Name, Conditions: fromConditions(format.Conditions), InFilename: format.InFilename,
	}
	if format.LadderID != 0 {
		out.LadderId, out.LadderName, out.Position = &format.LadderID, &format.LadderName, &format.Position
	}

	return out
}
