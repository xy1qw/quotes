package exchange

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/shopspring/decimal"
	"github.com/xy1qw/quotes/internal/domain"
)

var _ domain.ExchangeRates = (*RatesClient)(nil)

type RatesClient struct {
	api ClientWithResponses
}

func New(baseURL string, timeout time.Duration) (*RatesClient, error) {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	httpClient := &http.Client{Timeout: timeout}

	api, err := NewClientWithResponses(baseURL, WithHTTPClient(httpClient))
	if err != nil {
		return nil, err
	}

	return &RatesClient{api: *api}, nil
}

func (c *RatesClient) GetRate(ctx context.Context, base, quote string) (decimal.Decimal, error) {
	resp, err := c.api.GetLatestRatesWithResponse(ctx, CurrencyCode(base))
	if err != nil {
		return decimal.Decimal{}, err
	}

	if resp.HTTPResponse == nil {
		return decimal.Decimal{}, errors.New("exchange api: empty http response")
	}
	if resp.StatusCode() != http.StatusOK {
		return decimal.Decimal{}, fmt.Errorf("exchange api: unexpected status %d", resp.StatusCode())
	}

	body := resp.JSON200
	if body == nil {
		return decimal.Decimal{}, errors.New("exchange api: missing json body")
	}

	switch body.Result {
	case "success":
		if body.Rates == nil {
			return decimal.Decimal{}, errors.New("exchange api: success but rates is missing")
		}
		rates := *body.Rates
		rate, ok := rates[quote]
		if !ok {
			return decimal.Decimal{}, fmt.Errorf(`exchange api: unsupported code "%s"`, quote)
		}
		return decimal.NewFromFloat(rate), nil

	case "error":
		if body.ErrorType != nil && *body.ErrorType != "" {
			return decimal.Decimal{}, fmt.Errorf("exchange api error: %s", *body.ErrorType)
		}
		return decimal.Decimal{}, errors.New("exchange api error: unknown")

	default:
		return decimal.Decimal{}, fmt.Errorf("exchange api: unexpected result=%q", body.Result)
	}
}
