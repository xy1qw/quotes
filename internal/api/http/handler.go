package server

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/xy1qw/quotes/internal/domain"
)

var _ StrictServerInterface = (*QuotesHandler)(nil)

type QuotesService interface {
	CreateUpdate(ctx context.Context, base, quote string, idemKey *string) (uuid.UUID, error)
	GetQuoteUpdate(ctx context.Context, updateID uuid.UUID) (domain.QuoteUpdateWithResult, error)
	GetLastQuote(ctx context.Context, base, quote string) (domain.LastQuote, error)
}

type QuotesHandler struct {
	svc QuotesService
}

func NewQuotesHandler(svc QuotesService) *QuotesHandler { return &QuotesHandler{svc: svc} }

func (h *QuotesHandler) Healthz(ctx context.Context, _ HealthzRequestObject) (HealthzResponseObject, error) {
	return Healthz200TextResponse("ok"), nil
}

func (h *QuotesHandler) CreateQuoteUpdate(
	ctx context.Context,
	req CreateQuoteUpdateRequestObject,
) (CreateQuoteUpdateResponseObject, error) {
	if req.Body == nil {
		return CreateQuoteUpdate400JSONResponse{
			BadRequestJSONResponse: BadRequestJSONResponse{Error: "bad_request", Message: "missing request body"},
		}, nil
	}

	updateID, err := h.svc.CreateUpdate(
		ctx,
		string(req.Body.Base),
		string(req.Body.Quote),
		req.Params.IdempotencyKey,
	)
	if err != nil {
		return CreateQuoteUpdate500JSONResponse{
			InternalErrorJSONResponse: InternalErrorJSONResponse{Error: "internal", Message: "internal error"},
		}, nil
	}

	return CreateQuoteUpdate202JSONResponse{
		UpdateId:  openapi_types.UUID(updateID),
		Pair:      fmt.Sprintf("%s/%s", req.Body.Base, req.Body.Quote),
		Status:    Pending,
		Price:     nil,
		UpdatedAt: nil,
		Error:     nil,
	}, nil
}

func (h *QuotesHandler) GetQuoteUpdate(
	ctx context.Context,
	req GetQuoteUpdateRequestObject,
) (GetQuoteUpdateResponseObject, error) {
	id := uuid.UUID(req.UpdateId)

	res, err := h.svc.GetQuoteUpdate(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return GetQuoteUpdate404JSONResponse{
				NotFoundJSONResponse: NotFoundJSONResponse{Error: "not_found", Message: "quote update not found"},
			}, nil
		}
		return GetQuoteUpdate500JSONResponse{
			InternalErrorJSONResponse: InternalErrorJSONResponse{Error: "internal", Message: "internal error"},
		}, nil
	}

	api := toAPIQuoteUpdate(res)

	switch api.Status {
	case Pending, InProgress:
		return GetQuoteUpdate202JSONResponse(api), nil
	default:
		return GetQuoteUpdate200JSONResponse(api), nil
	}
}

func (h *QuotesHandler) GetLastQuote(
	ctx context.Context,
	req GetLastQuoteRequestObject,
) (GetLastQuoteResponseObject, error) {
	row, err := h.svc.GetLastQuote(ctx, string(req.Base), string(req.Quote))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return GetLastQuote404JSONResponse{
				NotFoundJSONResponse: NotFoundJSONResponse{Error: "not_found", Message: "quote not found"},
			}, nil
		}
		return GetLastQuote500JSONResponse{
			InternalErrorJSONResponse: InternalErrorJSONResponse{Error: "internal", Message: "internal error"},
		}, nil
	}

	pair := fmt.Sprintf("%s/%s", strings.ToUpper(string(req.Base)), strings.ToUpper(string(req.Quote)))

	return GetLastQuote200JSONResponse{
		Pair:      pair,
		Price:     row.Price.String(),
		UpdatedAt: row.FetchedAt,
	}, nil
}

func toAPIQuoteUpdate(in domain.QuoteUpdateWithResult) QuoteUpdate {
	u := in.Update

	pair := fmt.Sprintf("%s/%s", strings.ToUpper(u.Base), strings.ToUpper(u.Quote))

	var price *string
	var updatedAt *time.Time
	if in.Quote != nil {
		p := in.Quote.Price.String()
		price = &p

		t := in.Quote.FetchedAt
		updatedAt = &t
	}

	var errStr *string
	if u.Error != nil && *u.Error != "" {
		s := *u.Error
		errStr = &s
	}

	return QuoteUpdate{
		UpdateId:  openapi_types.UUID(u.ID),
		Pair:      pair,
		Status:    QuoteUpdateStatus(u.Status),
		Price:     price,
		UpdatedAt: updatedAt,
		Error:     errStr,
	}
}
