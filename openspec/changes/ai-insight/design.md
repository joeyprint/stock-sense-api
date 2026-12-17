# Design

## Context

- `stocks.Service.Signals(ctx, symbols)` (B12) rates finished daily bars; details and candles refresh a stock's bars at most once a minute through a shared cache (`refreshDailyBars`).
- `provider.Finnhub` has one client with a limiter (about 60/min); only `CompanyProfile` exists.
- `worker daily` runs jobs in order and stops at the first error; B9 emails on any warning or error log.
- Trial 16–17 Dec 2026 (scratchpad script, results in `docs/PLAN-PHASE2.md` B13.4): Flash-Lite answers in 2–9 s, about 3,300 tokens in and 330 out; the prompt with stance defined against the chart gives correct stances; Flash-Lite rates almost every stock HIGH; Gemini sometimes answers 503 "high demand".

## Goals / Non-Goals

**Goals:** one place writes an insight, used by the job and the stock route; facts (score, label, url, time) never come from the AI; changing model or provider touches one file; no repeat calls for the same stock and day.

**Non-Goals:** chat, insights for every stock in the market, news older than 3 days, translating headlines, insight history in the API, a paid plan (question 8 before v0.2.0).

## Decisions

1. **Package `internal/insight`** holds the prompt text, the answer check, the ranking and `Service`:
   - `Service.Stock(ctx, symbol)` → stored row for the latest finished day, else write, else stale row, else nil.
   - `Service.Write(ctx, symbol, signal)` used by the job and by `Stock`.
   - `Service.Ranked(ctx, page, pageSize)`, `Service.Market(ctx)`, `Service.WriteMarket(ctx)`.
   - Pure and table-tested: `prompt(...)`, `check(answer, newsSent)`, `rank(items)`.
2. **AI behind an interface:** `type Writer interface { Write(ctx, prompt string, schema *genai.Schema) (text string, usage Usage, err error) }`. `provider.Gemini` implements it with `google.golang.org/genai`: model constant `gemini-3.5-flash-lite`, JSON output with a response schema, one retry after 10 s on 429/503, an answer that is blocked or cut off counts as failed. Tests use a fake.
3. **Signal input from `stocks`:** new `stocks.Service.DailySignal(ctx, symbol)` refreshes the bars through the shared once-a-minute cache, then returns the signal and that day's change percent. The job calls `Signals` on the watchlist (bars were refreshed by `update-daily-bars` just before).
4. **News:** `Finnhub.CompanyNews(symbol, from, to)` (from = trading day − 2 days, to = today, newest 30) and `Finnhub.GeneralNews()` (newest 40), on the existing client and limiter. Headline and the first 300 characters of the summary go in the prompt, each with an id = its index.
5. **Prompt:** the trial prompt, with importance narrowed: `HIGH` only for news about the company itself in the last 2 days that can move the price a lot (earnings, guidance, lawsuit or investigation, regulation or export rules, merger, CEO change); stock-list articles and market moves are never `HIGH`. Summary 130–150 characters (not enforced in code; tuned later). The AI gives each news item a `tone` (`GOOD` / `BAD` / `MIXED`) and the code turns it into `stance` against the label (`stanceOf`), because Flash-Lite got that comparison wrong on 2 of 9 stocks. An answer with letters outside Thai and Latin is rejected (it once slipped Arabic letters into a summary).
6. **Tables (migration 00005):** `ai_insights(symbol, as_of_date, model, score, label, change_percent, importance, summary, points jsonb, news jsonb, input_tokens, output_tokens, created_at, PRIMARY KEY (symbol, as_of_date))`, `market_insights(as_of_date PRIMARY KEY, model, items jsonb, input_tokens, output_tokens, created_at)`. Insert with `ON CONFLICT DO NOTHING`, then read back, so two parallel first views store one row. `shortcut:` both views may call the AI once; fine for one user.
7. **Latest finished trading day:** the stock's signal `asOfDate`. For the market (route `stale` and job): the newest finished date in `daily_bars`, one query.
8. **Ranking in Go:** the newest row per active watchlist stock plus the label of its newest earlier row (one sqlc query with `DISTINCT ON` and a lateral subquery); sort and page in Go like the watchlist (at most 50).
9. **Concurrency:** the job writes with at most 5 at once (`errgroup.SetLimit(5)` from `golang.org/x/sync`, already in `go.mod`). The stock route waits at most 20 s.
10. **Logs:** a failed stock or market call logs at info (B9 emails on every warning, and a busy Gemini fails a stock now and then); more than half of the AI calls failing logs an error, which emails. The job logs one summary line. No key → warn once and skip.

## Risks / Trade-offs

- [Free tier limit of Flash-Lite unknown; a 50-stock watchlist needs about 55 calls a day plus first views] → done-when checks the first week; on 429 the stock keeps yesterday's insight (`stale: true`), and question 8 decides a paid plan.
- [Free tier: Google may use the prompts] → only public headlines and chart numbers; no personal data.
- [AI wording is not advice] → the prompt forbids buy/sell orders and price targets; the FE shows a fixed disclaimer.
- [Gemini 503 at busy times] → one retry; then stale insight.
- [Importance too often HIGH] → narrower definition (decision 5), checked in task 4.2 on 10 stocks.

## Migration Plan

Migration 00005 adds two tables, nothing changed in existing ones. Ships with v0.2.0; Joey adds `GEMINI_API_KEY` to Secret Manager first; rollback is the previous image (the tables stay, unused).
