package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

func TestSendRetriesOnce(t *testing.T) {
	for _, testCase := range []struct {
		name      string
		statuses  []int
		want      int
		wantCalls int32
	}{
		{"429 then 200", []int{429, 200}, 200, 2},
		{"429 twice returns the second 429", []int{429, 429, 200}, 429, 2},
		{"200 first time", []int{200}, 200, 1},
		{"500 is not retried", []int{500, 200}, 500, 1},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			var calls atomic.Int32
			fakeProvider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				call := calls.Add(1)
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(testCase.statuses[call-1])
			}))
			defer fakeProvider.Close()
			req, _ := http.NewRequest(http.MethodGet, fakeProvider.URL, nil)
			resp, err := send(context.Background(), fakeProvider.Client(), rate.NewLimiter(rate.Inf, 1), req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != testCase.want || calls.Load() != testCase.wantCalls {
				t.Fatalf("status %d after %d calls, want %d after %d", resp.StatusCode, calls.Load(), testCase.want, testCase.wantCalls)
			}
		})
	}
}

func TestRetryWait(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	for _, testCase := range []struct {
		name   string
		header http.Header
		want   time.Duration
	}{
		{"Retry-After seconds", http.Header{"Retry-After": {"3"}}, 3 * time.Second},
		{"X-RateLimit-Reset UNIX time", http.Header{"X-Ratelimit-Reset": {"1800000005"}}, 5 * time.Second},
		{"reset in the past", http.Header{"X-Ratelimit-Reset": {"1799999990"}}, 0},
		{"capped at a minute", http.Header{"Retry-After": {"600"}}, time.Minute},
		{"no hint", http.Header{}, time.Second},
	} {
		if got := retryWait(testCase.header, now); got != testCase.want {
			t.Errorf("%s: got %v, want %v", testCase.name, got, testCase.want)
		}
	}
}

// A full Alpaca bucket lets a page of parallel calls through without waiting.
func TestAlpacaBurst(t *testing.T) {
	limiter := rate.NewLimiter(alpacaLimiter.Limit(), alpacaLimiter.Burst())
	start := time.Now()
	for range 50 {
		if err := limiter.Wait(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if waited := time.Since(start); waited > 100*time.Millisecond {
		t.Fatalf("50 calls waited %v", waited)
	}
	if alpacaLimiter.Burst() != 200 || finnhubLimiter.Burst() != 60 {
		t.Fatalf("bursts %d and %d, want 200 and 60", alpacaLimiter.Burst(), finnhubLimiter.Burst())
	}
}
