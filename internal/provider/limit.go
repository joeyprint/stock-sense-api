package provider

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"golang.org/x/time/rate"
)

// One bucket per provider for the whole process: every client shares the account's quota.
// The burst equals the per-minute limit, so a full bucket lets a page of parallel calls through at once.
var (
	alpacaLimiter  = rate.NewLimiter(rate.Limit(200.0/60), 200) // Alpaca Basic: 200 requests a minute
	finnhubLimiter = rate.NewLimiter(rate.Limit(60.0/60), 60)   // Finnhub free: about 60 a minute
)

const (
	maxRetryWait     = 60 * time.Second
	defaultRetryWait = time.Second
)

// send waits for a token, sends req, and on 429 waits for the provider's reset hint and retries once.
// req must have no body, so it can be sent twice.
func send(ctx context.Context, client *http.Client, limiter *rate.Limiter, req *http.Request) (*http.Response, error) {
	for attempt := 0; ; attempt++ {
		if err := limiter.Wait(ctx); err != nil {
			return nil, err
		}
		resp, err := client.Do(req.Clone(ctx))
		if err != nil || resp.StatusCode != http.StatusTooManyRequests || attempt == 1 {
			return resp, err
		}
		wait := retryWait(resp.Header, time.Now())
		resp.Body.Close()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
}

// retryWait reads Retry-After (seconds) or X-RateLimit-Reset (UNIX seconds), capped at a minute.
func retryWait(header http.Header, now time.Time) time.Duration {
	wait := defaultRetryWait
	if seconds, err := strconv.Atoi(header.Get("Retry-After")); err == nil {
		wait = time.Duration(seconds) * time.Second
	} else if reset, err := strconv.ParseInt(header.Get("X-RateLimit-Reset"), 10, 64); err == nil {
		wait = time.Unix(reset, 0).Sub(now)
	}
	return min(max(wait, 0), maxRetryWait)
}
