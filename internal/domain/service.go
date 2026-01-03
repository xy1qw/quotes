package domain

import (
	"context"
	"strings"

	"github.com/google/uuid"
)

type QuotesService struct {
	repo     QuoteRepository
	notifier Notifier
}

func NewQuotesService(repo QuoteRepository, notifier Notifier) *QuotesService {
	return &QuotesService{repo: repo, notifier: notifier}
}

func (s *QuotesService) CreateUpdate(ctx context.Context, base, quote string, idemKey *string) (uuid.UUID, error) {
	var idem *string
	if idemKey != nil {
		v := strings.TrimSpace(*idemKey)
		if v != "" {
			idem = &v
		}
	}

	id, err := s.repo.CreateQuoteUpdate(ctx, base, quote, idem)
	if err != nil {
		return uuid.Nil, err
	}

	if s.notifier != nil {
		s.notifier.Wake()
	}

	return id, nil
}

func (s *QuotesService) GetQuoteUpdate(ctx context.Context, updateID uuid.UUID) (QuoteUpdateWithResult, error) {
	return s.repo.GetQuoteUpdateWithResult(ctx, updateID)
}

func (s *QuotesService) GetLastQuote(ctx context.Context, base, quote string) (LastQuote, error) {
	return s.repo.GetLastQuoteByPair(ctx, base, quote)
}

