package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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

func TestAlpacaDailyBars(t *testing.T) {
	start := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	var requests []string
	fakeAlpaca := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		requests = append(requests, query.Get("page_token"))
		want := map[string]string{"symbols": "AAPL,NVDA", "timeframe": "1Day", "feed": "sip", "adjustment": "split", "limit": "10000", "start": "2026-11-03T00:00:00Z", "end": "2026-12-07T00:00:00Z"}
		for name, value := range want {
			if query.Get(name) != value {
				t.Errorf("%s = %q, want %q", name, query.Get(name), value)
			}
		}
		if r.URL.Path != "/v2/stocks/bars" || r.Header.Get("APCA-API-KEY-ID") != "id" {
			t.Errorf("unexpected request %s", r.URL)
		}
		// The first page ends inside NVDA's bars, so NVDA continues on page two.
		if query.Get("page_token") == "" {
			_, _ = w.Write([]byte(`{"bars":{"AAPL":[{"t":"2026-12-04T05:00:00Z","c":280,"v":1000}],"NVDA":[{"t":"2026-12-04T05:00:00Z","c":180,"v":2000}]},"next_page_token":"page-2"}`))
			return
		}
		_, _ = w.Write([]byte(`{"bars":{"NVDA":[{"t":"2026-12-05T05:00:00Z","c":182,"v":3000}]},"next_page_token":null}`))
	}))
	defer fakeAlpaca.Close()

	barsBySymbol, err := NewAlpaca(fakeAlpaca.URL, "id", "secret").DailyBars(context.Background(), []string{"AAPL", "NVDA"}, start, end)
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 || requests[1] != "page-2" {
		t.Fatalf("page tokens sent = %q, want first page then page-2", requests)
	}
	if len(barsBySymbol["AAPL"]) != 1 || len(barsBySymbol["NVDA"]) != 2 || barsBySymbol["NVDA"][1].Close != 182 || barsBySymbol["NVDA"][1].Volume != 3000 {
		t.Fatalf("bars = %+v", barsBySymbol)
	}

	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"subscription does not permit querying recent SIP data"}`))
	}))
	defer failing.Close()
	if _, err := NewAlpaca(failing.URL, "id", "secret").DailyBars(context.Background(), []string{"AAPL"}, start, end); err == nil || !strings.Contains(err.Error(), "alpaca bars: status 403") {
		t.Fatalf("err = %v, want alpaca bars: status 403", err)
	}
}

func TestAlpacaLatestMinuteBar(t *testing.T) {
	end := time.Date(2026, 12, 9, 2, 45, 0, 0, time.UTC)
	testCases := []struct {
		name      string
		body      string
		wantFound bool
	}{
		{"overnight bar", `{"bars":{"NVDA":[{"t":"2026-12-09T02:45:00Z","o":128.56,"h":128.81,"l":128.48,"c":128.81,"v":38656}]},"next_page_token":"x"}`, true},
		{"no bars in 7 days", `{"bars":{},"next_page_token":null}`, false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			fakeAlpaca := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				query := r.URL.Query()
				want := map[string]string{"symbols": "NVDA", "timeframe": "1Min", "feed": "sip", "adjustment": "split", "sort": "desc", "limit": "1",
					"start": "2026-12-02T02:45:00Z", "end": "2026-12-09T02:45:00Z"}
				for name, value := range want {
					if query.Get(name) != value {
						t.Errorf("%s = %q, want %q", name, query.Get(name), value)
					}
				}
				_, _ = w.Write([]byte(testCase.body))
			}))
			defer fakeAlpaca.Close()

			bar, found, err := NewAlpaca(fakeAlpaca.URL, "id", "secret").LatestMinuteBar(context.Background(), "NVDA", end)
			if err != nil {
				t.Fatal(err)
			}
			if found != testCase.wantFound || (found && (bar.Close != 128.81 || !bar.Time.Equal(end))) {
				t.Fatalf("bar = %+v, found = %v", bar, found)
			}
		})
	}
}

func TestAlpacaClock(t *testing.T) {
	fakeAlpaca := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/clock" {
			t.Errorf("unexpected request %s", r.URL)
		}
		_, _ = w.Write([]byte(`{"is_open":false,"next_close":"2026-12-09T16:00:00-05:00","next_open":"2026-12-09T09:30:00-05:00","timestamp":"2026-12-08T22:01:12.4-05:00"}`))
	}))
	defer fakeAlpaca.Close()

	clock, err := NewAlpaca(fakeAlpaca.URL, "id", "secret").Clock(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if clock.IsOpen || !clock.NextOpen.Equal(time.Date(2026, 12, 9, 14, 30, 0, 0, time.UTC)) || !clock.NextClose.Equal(time.Date(2026, 12, 9, 21, 0, 0, 0, time.UTC)) {
		t.Fatalf("clock = %+v", clock)
	}
}

func TestAlpacaIntradayBars(t *testing.T) {
	start := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 10, 15, 17, 0, 0, time.UTC)
	fakeAlpaca := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		want := map[string]string{"symbols": "NVDA", "timeframe": "5Min", "feed": "sip", "adjustment": "split", "start": "2026-12-05T09:00:00Z", "end": "2026-12-10T15:17:00Z"}
		for name, value := range want {
			if query.Get(name) != value {
				t.Errorf("%s = %q, want %q", name, query.Get(name), value)
			}
		}
		_, _ = w.Write([]byte(`{"bars":{"NVDA":[{"t":"2026-12-10T15:05:00Z","o":128,"h":129,"l":127.5,"c":128.6,"v":5000},{"t":"2026-12-10T15:10:00Z","o":128.6,"h":128.9,"l":128.4,"c":128.7,"v":4200}]},"next_page_token":null}`))
	}))
	defer fakeAlpaca.Close()

	bars, err := NewAlpaca(fakeAlpaca.URL, "id", "secret").IntradayBars(context.Background(), "NVDA", "5Min", start, end)
	if err != nil {
		t.Fatal(err)
	}
	if len(bars) != 2 || bars[1].Open != 128.6 || bars[1].High != 128.9 || bars[1].Low != 128.4 || bars[1].Close != 128.7 || bars[1].Volume != 4200 {
		t.Fatalf("bars = %+v", bars)
	}
}
