package provider

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"time"
)

// CompanyProfile is the part of a Finnhub /stock/profile2 answer we store.
type CompanyProfile struct {
	Name                 string  `json:"name"`
	Industry             string  `json:"finnhubIndustry"`
	LogoURL              string  `json:"logo"`
	Website              string  `json:"weburl"`
	IPODate              string  `json:"ipo"`                  // YYYY-MM-DD
	MarketCapMillionsUSD float64 `json:"marketCapitalization"` // Finnhub sends millions
}

// Finnhub calls the Finnhub REST API.
type Finnhub struct {
	baseURL, token string
	http           *http.Client
}

func NewFinnhub(baseURL, token string) *Finnhub {
	return &Finnhub{baseURL: baseURL, token: token, http: &http.Client{Timeout: 10 * time.Second}}
}

// CompanyProfile returns the profile, or found = false when Finnhub answers an empty
// object (ETFs on the free plan, unknown tickers).
func (client *Finnhub) CompanyProfile(ctx context.Context, symbol string) (profile CompanyProfile, found bool, err error) {
	if err := client.get(ctx, "/stock/profile2", url.Values{"symbol": {symbol}}, &profile); err != nil {
		return CompanyProfile{}, false, fmt.Errorf("finnhub profile: %w", err)
	}
	return profile, profile.Name != "", nil
}

// News is one Finnhub news item.
type News struct {
	Headline string `json:"headline"`
	Source   string `json:"source"`
	URL      string `json:"url"`
	Summary  string `json:"summary"`
	Time     int64  `json:"datetime"` // UNIX seconds
}

// CompanyNews returns at most limit news items about symbol published from one New York day to
// another (both included), newest first.
func (client *Finnhub) CompanyNews(ctx context.Context, symbol string, from, to time.Time, limit int) ([]News, error) {
	var items []News
	query := url.Values{"symbol": {symbol}, "from": {from.Format(time.DateOnly)}, "to": {to.Format(time.DateOnly)}}
	if err := client.get(ctx, "/company-news", query, &items); err != nil {
		return nil, fmt.Errorf("finnhub company news: %w", err)
	}
	return newest(items, limit), nil
}

// GeneralNews returns at most limit market-wide news items, newest first.
func (client *Finnhub) GeneralNews(ctx context.Context, limit int) ([]News, error) {
	var items []News
	if err := client.get(ctx, "/news", url.Values{"category": {"general"}}, &items); err != nil {
		return nil, fmt.Errorf("finnhub general news: %w", err)
	}
	return newest(items, limit), nil
}

func newest(items []News, limit int) []News {
	slices.SortStableFunc(items, func(first, second News) int { return cmp.Compare(second.Time, first.Time) })
	return items[:min(limit, len(items))]
}

// get sends one GET through the Finnhub limiter and decodes the JSON answer into result.
func (client *Finnhub) get(ctx context.Context, path string, query url.Values, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, client.baseURL+path+"?"+query.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Finnhub-Token", client.token) // a header keeps the token out of URLs and logs
	resp, err := send(ctx, client.http, finnhubLimiter, req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return fmt.Errorf("status %d: %s", resp.StatusCode, body)
	}
	if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	return nil
}
