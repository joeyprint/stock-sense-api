package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAlpacaAssets(t *testing.T) {
	testCases := []struct {
		name      string
		status    int
		body      string
		wantErr   string
		wantCount int
	}{
		{"ok", 200, `[{"symbol":"AAPL","name":"Apple Inc.","exchange":"NASDAQ","tradable":true,"fractionable":true,"class":"us_equity"}]`, "", 1},
		{"provider error", 403, `{"message":"forbidden"}`, "status 403: {\"message\":\"forbidden\"}", 0},
		{"invalid json", 200, `[{"symbol":`, "decode", 0},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			fakeAlpaca := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v2/assets" || r.URL.Query().Get("status") != "active" || r.URL.Query().Get("asset_class") != "us_equity" {
					t.Errorf("unexpected request %s", r.URL)
				}
				if r.Header.Get("APCA-API-KEY-ID") != "id" || r.Header.Get("APCA-API-SECRET-KEY") != "secret" {
					t.Errorf("missing auth headers")
				}
				w.WriteHeader(testCase.status)
				_, _ = w.Write([]byte(testCase.body))
			}))
			defer fakeAlpaca.Close()

			assets, err := NewAlpaca(fakeAlpaca.URL, "id", "secret").Assets(context.Background())
			if testCase.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), testCase.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, testCase.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(assets) != testCase.wantCount || assets[0] != (Asset{Symbol: "AAPL", Name: "Apple Inc.", Exchange: "NASDAQ", Tradable: true, Fractionable: true}) {
				t.Fatalf("assets = %+v", assets)
			}
		})
	}
}
