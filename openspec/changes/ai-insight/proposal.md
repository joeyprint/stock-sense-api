# Proposal

## Why

The signal (B12) reads only the chart. Joey wants to know each morning what the news says about the stocks he holds and whether it agrees with the chart, to decide whether to keep going, stop, or look closer. The hi-fi has an AI insight on the stock page and on the Overview (FE step F10).

## What Changes

- Gemini `gemini-3.5-flash-lite` on the free tier (Joey, 16–17 Dec 2026; trial of 10 real stocks in `docs/PLAN-PHASE2.md` B13.4) writes a short Thai insight from the chart signal and Finnhub news. Google's Go SDK `google.golang.org/genai`, key `GEMINI_API_KEY`.
- Each insight: `summary` (about 130–150 characters), 2–3 chart `points`, at most 5 `news` items with `why` and `stance` against the chart (`SUPPORTS` / `AGAINST` / `NEUTRAL`), `importance` (`HIGH` / `MEDIUM` / `LOW`). The label stays the chart signal; Gemini never sets it.
- The morning job writes an insight for every active watchlist stock with a signal, then one market-news insight. Stored per stock and trading day, so reruns and weekends make no new calls.
- `GET /api/v1/stocks/{symbol}/insight`: the stored insight of the latest finished trading day; written on first view when missing (stocks outside the watchlist, or added after 05:30); the newest older one with `stale: true` when Gemini fails.
- `GET /api/v1/insights?page=&pageSize=`: the watchlist's insights ranked (label changed, HIGH importance, move ≥ 3 %, |score|) with `highlights`, paged like the watchlist.
- `GET /api/v1/market/insight`: the market-news insight of the morning job.
- API contract agreed on 16 Dec 2026 (B13.1, PR #25).

## Capabilities

### New Capabilities

- `insights`: AI insight per stock and for the market, how it is written, stored, ranked and served.

### Modified Capabilities

- `system`: `worker daily` gains a fourth step, `ai-insight`, that never fails the run.

## Impact

- Code: new `internal/insight` (prompt, answer check, ranking, service), `internal/provider/gemini.go`, Finnhub news calls, job `ai-insight`, 3 routes, `openapi.yaml`, Bruno folders `insights/` and `market/`.
- Migration `00005`: tables `ai_insights` and `market_insights`.
- New dependency `google.golang.org/genai` (Joey, 16 Dec 2026).
- New secret `GEMINI_API_KEY` for both the API and the job; Joey adds it to Secret Manager before the v0.2.0 deploy.
- Free tier: Google may use what we send (public news headlines and chart numbers, no personal data).
