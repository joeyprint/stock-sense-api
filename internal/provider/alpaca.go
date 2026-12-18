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
	// A watchlist page fetches up to 50 quotes in parallel; keeping that many connections open saves
	// a TLS handshake (about 0.5 s from Bangkok) per call on the next refresh.
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 50
	return &Alpaca{baseURL: baseURL, keyID: keyID, secretKey: secretKey, http: &http.Client{Timeout: 60 * time.Second, Transport: transport}}
}

// Assets lists every active US equity in one unpaginated response (~14k assets, ~6.5 MB).
func (client *Alpaca) Assets(ctx context.Context) ([]Asset, error) {
	var assets []Asset
	if err := client.getJSON(ctx, "/v2/assets?status=active&asset_class=us_equity", &assets); err != nil {
		return nil, fmt.Errorf("alpaca assets: %w", err)
	}
	return assets, nil
}

// Bar is one SIP bar (daily or 1-minute).
type Bar struct {
	Time   time.Time `json:"t"`
	Open   float64   `json:"o"`
	High   float64   `json:"h"`
	Low    float64   `json:"l"`
	Close  float64   `json:"c"`
	Volume float64   `json:"v"`
}

// DailyBars returns SIP daily bars per symbol between start and end,
// following next_page_token because the bar limit counts across all symbols.
// Prices and volumes are split-adjusted: after a split Alpaca restates every earlier bar.
// A daily bar's close is the official regular-session close; its volume includes extended hours.
// Call it on a client built with the data API URL. Keep end at least 15 minutes old (free SIP plan):
// it is sent as a full time because an end date of today is refused with 403.
func (client *Alpaca) DailyBars(ctx context.Context, symbols []string, start, end time.Time) (map[string][]Bar, error) {
	return client.bars(ctx, symbols, "1Day", start, end)
}

// IntradayBars returns one symbol's SIP bars of timeframe ("1Min", "5Min") from start to end, oldest first,
// in every session. Same rules as DailyBars: data API client, end at least 15 minutes old.
func (client *Alpaca) IntradayBars(ctx context.Context, symbol, timeframe string, start, end time.Time) ([]Bar, error) {
	barsBySymbol, err := client.bars(ctx, []string{symbol}, timeframe, start, end)
	return barsBySymbol[symbol], err
}

// FiveMinuteBars returns many symbols' SIP 5-minute bars from start to end in one request (paged),
// in every session. Same rules as DailyBars.
func (client *Alpaca) FiveMinuteBars(ctx context.Context, symbols []string, start, end time.Time) (map[string][]Bar, error) {
	return client.bars(ctx, symbols, "5Min", start, end)
}

func (client *Alpaca) bars(ctx context.Context, symbols []string, timeframe string, start, end time.Time) (map[string][]Bar, error) {
	barsBySymbol := map[string][]Bar{}
	pageToken := ""
	for {
		params := url.Values{
			"symbols":    {strings.Join(symbols, ",")},
			"timeframe":  {timeframe},
			"feed":       {"sip"},
			"adjustment": {"split"},
			"limit":      {"10000"},
			"start":      {start.UTC().Format(time.RFC3339)},
			"end":        {end.UTC().Format(time.RFC3339)},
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

// LatestMinuteBar returns the newest SIP 1-minute bar at or before end in any session
// (pre-market, regular, after-hours, overnight), looking back 7 days to cover long weekends.
// found is false when there is no bar in that window. Call it on the data API client
// with end at least 15 minutes old.
func (client *Alpaca) LatestMinuteBar(ctx context.Context, symbol string, end time.Time) (bar Bar, found bool, err error) {
	params := url.Values{
		"symbols":    {symbol},
		"timeframe":  {"1Min"},
		"feed":       {"sip"},
		"adjustment": {"split"}, // same scale as the daily closes it is compared with
		"sort":       {"desc"},
		"limit":      {"1"},
		"start":      {end.AddDate(0, 0, -7).UTC().Format(time.RFC3339)},
		"end":        {end.UTC().Format(time.RFC3339)},
	}
	var page struct {
		Bars map[string][]Bar `json:"bars"`
	}
	if err := client.getJSON(ctx, "/v2/stocks/bars?"+params.Encode(), &page); err != nil {
		return Bar{}, false, fmt.Errorf("alpaca latest bar: %w", err)
	}
	if bars := page.Bars[symbol]; len(bars) > 0 {
		return bars[0], true, nil
	}
	return Bar{}, false, nil
}

// MarketClock is the US market state from Alpaca's clock.
type MarketClock struct {
	IsOpen    bool      `json:"is_open"`
	NextOpen  time.Time `json:"next_open"`
	NextClose time.Time `json:"next_close"`
}

// Clock returns the market clock. Call it on a client built with the trading API URL.
func (client *Alpaca) Clock(ctx context.Context) (MarketClock, error) {
	var clock MarketClock
	if err := client.getJSON(ctx, "/v2/clock", &clock); err != nil {
		return MarketClock{}, fmt.Errorf("alpaca clock: %w", err)
	}
	return clock, nil
}

func (client *Alpaca) getJSON(ctx context.Context, pathAndQuery string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, client.baseURL+pathAndQuery, nil)
	if err != nil {
		return err
	}
	req.Header.Set("APCA-API-KEY-ID", client.keyID)
	req.Header.Set("APCA-API-SECRET-KEY", client.secretKey)
	resp, err := send(ctx, client.http, alpacaLimiter, req)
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
