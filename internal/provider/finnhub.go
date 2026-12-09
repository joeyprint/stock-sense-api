package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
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
// shortcut: no rate limiter (free plan ~60/min); B6 adds the token bucket.
func (client *Finnhub) CompanyProfile(ctx context.Context, symbol string) (profile CompanyProfile, found bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, client.baseURL+"/stock/profile2?symbol="+url.QueryEscape(symbol), nil)
	if err != nil {
		return CompanyProfile{}, false, err
	}
	req.Header.Set("X-Finnhub-Token", client.token) // a header keeps the token out of URLs and logs
	resp, err := client.http.Do(req)
	if err != nil {
		return CompanyProfile{}, false, fmt.Errorf("finnhub profile: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return CompanyProfile{}, false, fmt.Errorf("finnhub profile: status %d: %s", resp.StatusCode, body)
	}
	if err := json.NewDecoder(resp.Body).Decode(&profile); err != nil {
		return CompanyProfile{}, false, fmt.Errorf("finnhub profile: decode: %w", err)
	}
	return profile, profile.Name != "", nil
}
