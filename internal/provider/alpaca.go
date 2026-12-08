package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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

// Alpaca calls the Alpaca trading API (asset master, clock).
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, client.baseURL+"/v2/assets?status=active&asset_class=us_equity", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("APCA-API-KEY-ID", client.keyID)
	req.Header.Set("APCA-API-SECRET-KEY", client.secretKey)

	resp, err := client.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("alpaca assets: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return nil, fmt.Errorf("alpaca assets: status %d: %s", resp.StatusCode, body)
	}
	var assets []Asset
	if err := json.NewDecoder(resp.Body).Decode(&assets); err != nil {
		return nil, fmt.Errorf("alpaca assets: decode: %w", err)
	}
	return assets, nil
}
