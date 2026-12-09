package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Asset is the part of an Alpaca asset we store.
type Asset struct {
	Symbol       string `json:"symbol"`
	Name         string `json:"name"`
	Exchange     string `json:"exchange"`
	Tradable     bool   `json:"tradable"`
	Fractionable bool   `json:"fractionable"`
}

// Alpaca calls one Alpaca API: the trading API (assets) or the data API (bars),
// depending on the base URL it is built with.
type Alpaca struct {
	baseURL, keyID, secretKey string
	http                      *http.Client
}

func NewAlpaca(baseURL, keyID, secretKey string) *Alpaca {
	return &Alpaca{baseURL: baseURL, keyID: keyID, secretKey: secretKey, http: &http.Client{Timeout: 60 * time.Second}}
}

// Assets lists every active US equity in one unpaginated response (~14k assets, ~6.5 MB).
// shortcut: no rate limiter, one request per run; B6 adds the token bucket.
func (client *Alpaca) Assets(ctx context.Context) ([]Asset, error) {
	var assets []Asset
	if err := client.getJSON(ctx, "/v2/assets?status=active&asset_class=us_equity", &assets); err != nil {
		return nil, fmt.Errorf("alpaca assets: %w", err)
	}
	return assets, nil
}

// Bar is one daily SIP bar; only the fields the app uses are decoded.
type Bar struct {
	Time   time.Time `json:"t"`
	Close  float64   `json:"c"`
	Volume float64   `json:"v"`
}

// DailyBars returns SIP daily bars per symbol between start and end (inclusive dates),
// following next_page_token because the bar limit counts across all symbols.
// Call it on a client built with the data API URL. Keep end at least 15 minutes old (free SIP plan).
// shortcut: no rate limiter, ~28 sequential requests per run; B6 adds the token bucket.
func (client *Alpaca) DailyBars(ctx context.Context, symbols []string, start, end time.Time) (map[string][]Bar, error) {
	barsBySymbol := map[string][]Bar{}
	pageToken := ""
	for {
		params := url.Values{
			"symbols":    {strings.Join(symbols, ",")},
			"timeframe":  {"1Day"},
			"feed":       {"sip"},
			"adjustment": {"raw"},
			"limit":      {"10000"},
			"start":      {start.Format(time.DateOnly)},
			"end":        {end.Format(time.DateOnly)},
		}
		if pageToken != "" {
			params.Set("page_token", pageToken)
		}
		var page struct {
			Bars          map[string][]Bar `json:"bars"`
			NextPageToken *string          `json:"next_page_token"`
		}
		if err := client.getJSON(ctx, "/v2/stocks/bars?"+params.Encode(), &page); err != nil {
			return nil, fmt.Errorf("alpaca bars: %w", err)
		}
		for symbol, bars := range page.Bars {
			barsBySymbol[symbol] = append(barsBySymbol[symbol], bars...)
		}
		if page.NextPageToken == nil || *page.NextPageToken == "" {
			return barsBySymbol, nil
		}
		pageToken = *page.NextPageToken
	}
}

func (client *Alpaca) getJSON(ctx context.Context, pathAndQuery string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, client.baseURL+pathAndQuery, nil)
	if err != nil {
		return err
	}
	req.Header.Set("APCA-API-KEY-ID", client.keyID)
	req.Header.Set("APCA-API-SECRET-KEY", client.secretKey)
	resp, err := client.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return fmt.Errorf("status %d: %s", resp.StatusCode, body)
	}
	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	return nil
}
