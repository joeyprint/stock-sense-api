# Phase 2 backend plan: indicators, signals, AI insight

Status: v0.2.0 released 18 Dec 2026 (B10–B15 and the header price fix). B8 done, released as v0.1.1 (14 Dec 2026). B9 done (14 Dec 2026, no release needed). B10 done (15 Dec 2026). B11 done (15 Dec 2026, not released yet). B12 done (16 Dec 2026, PR #21, #22, not released yet). B13 done (17 Dec 2026, PR #25–#29, not released yet; B13.7 Secret Manager and the first-week quota check wait for the v0.2.0 deploy). B14 done and B15 done (18 Dec 2026, PR #32–#34, not released yet). Next: release v0.2.0 with B13–B15 (the VWAP check and Joey's Secret Manager step first). Open questions at the end. Source: artifact "แผน Phase 2 Indicator และ AI Insight" (slug d906b3d1-d2cd-47bc-8f7a-3db88f20b733). Phase 1: `docs/PLAN.md`.
Sizes: S = 0.5–1 day, M = 2–3 days, L = 4–5 days.

## Order

| # | Step | Size | Needs | Routes | Why here |
|---|---|---|---|---|---|
| 1 | B8 Correct price history | S | – | none (values change) | Fixes a live Phase 1 bug; every indicator depends on it |
| 2 | B9 Job alert email | S | – | none | All later steps rely on the 05:30 job |
| 3 | B10 Indicator engine | M–L | B8 | none | Pure math, no risk to the running API |
| 4 | B11 Indicators API | M | B10 | 1 new | FE F7 can start |
| 5 | B12 Signals | M | B10 | 2 extended | FE F8 can start |
| 6 | B13 AI insight | M–L | B12 | 3 new | FE F10 can start |
| 7 | B14 VWAP on 1H | S | B11 | 1 extended | FE chart 1H gets VWAP |
| 8 | B15 Watchlist day line | S | – | 3 extended | FE F12 can start |

Each step merges to `develop` when done and the app works after each one. Phase 2 is released once, as v0.2.0, after B13 (Joey, 15 Dec 2026); production stays on v0.1.1 until then. Moved 18 Dec 2026 (Joey, through the FE session): v0.2.0 waits for B14 and B15 and ships B13–B15 together.

## How each step runs (same as Phase 1)

1. `/openspec-propose` → Joey reads it.
2. **API gate**: request, response, errors go to Joey. No handler code before approval.
3. `/openspec-apply-change`, one commit per numbered group, each shown before committing.
4. `openapi.yaml` + Bruno + "done when" check + `make lint test-all`.
5. `/openspec-archive-change`, tick boxes here and in the artifact (`SUB` object, 0 → 1).

## Keep Phase 1 working

- API changes only **add** fields or routes. No rename, no removal, no type change.
- `signal` failing → `null` + log, never a failed page (same rule as provider failures today).
- Existing tests stay as they are. Only expected edits: `adjustment` and history length in `provider/alpaca_test.go`, `stocks/daily_bars_test.go`, `job/daily_bars_test.go`, and new methods on test fakes.
- Before/after check per step: save the JSON of details, candles (6 ranges) and watchlist for AAPL (no split), compare after the change; only new fields may differ.
- Migrations only add tables, so a rollback to the previous revision still runs.

## Structure (what keeps it untangled)

```
httpapi ──► stocks, watchlist, insights        HTTP only: parse, validate, envelope
             stocks ──► signals ──► indicator  pure math, no DB, no network, no clock
             stocks ──► insights ──► queries
job     ──► stocks, insights, provider
```

- Arrows go one way. `indicator` and `signals` import nothing above them → rules can change without touching routes.
- `indicator` holds one catalog: id, placement, levels, compute function. New indicator = one function + one catalog row + one test; route, validation and response shape do not change.
- The AI model sits behind one small interface in the job (like `BarSource`): tests use a fake, changing model or provider touches one file.
- Not building: plugin system, user-defined periods, settings tables, event queue. Add when a feature needs them.

---

## B8 Correct price history · `done`

Checked 14 Dec 2026 on real data:
- **Splits are not adjusted** (`adjustment=raw`). NFLX goes 1112.17 → 110.29 on 17 Nov 2025, SNDK 755.16 → 79.24 on 20 Nov 2026 (also TQQQ, NVDL). Charts and % change are wrong today: SNDK 6M compares with 1980.10. EMA/RSI would be wrong for months. With `adjustment=split` these four jumps disappear.
- **2 years is too short for EMA 200.** NVDA: 192.90 with 2 years, 193.18 with 5 or 10. At the left edge of the 1Y chart: 160.31 vs 163.70. Weekly EMA 50: 188.53 vs 189.21. With 5 years all match 10 years to 2 decimals.

- [x] B8.1 Migration: wider price columns (VCIG's adjusted price reaches 1.15 × 10¹⁰ and would fail the whole job). Alpaca bars use `adjustment=split`; history constant 2 → 5 years (1,254 bars a stock, still one Alpaca page)
- [x] B8.2 `update-daily-bars` fetches the full 5 years for every stored stock each morning, so a new split corrects itself and old 2-year rows are filled. About 13 pages per 100 stocks, limit is 200 a minute. Request-time top-up stays as it is
- [x] B8.3 `SaveDailyBars` skips rows that did not change (`IS DISTINCT FROM`), so the morning run does not rewrite the table on Neon
- [x] B8.4 Update specs `stocks`, `watchlist` and the "2 years" text in `openapi.yaml`
- [x] B8.5 Deploy, run `stocksense-daily` once: v0.1.1, 21 stocks, 15,775 rows changed
- [x] Done when: no split jump left for NFLX, SNDK, TQQQ, NVDL; SNDK prices match TradingView; AAPL bars of finished days identical; second job run changes 0 finished days

Checked locally 14 Dec 2026: the first job run changed 17,181 rows for 25 stocks, the second 0 (about 3.5 s each). SNDK 6M went from −95.61% to −65.04%; AAPL's finished days are identical. Split-adjusted closes of 6 stocks match Yahoo Finance over 5 years (6,479 days, 2 of them off by more than 0.1%, worst 0.141%). First view of a new stock: 1.16 s before, 1.22 s after.

Checked on production 14 Dec 2026: SNDK 6M went from −95.64% to −65.19%; its 251 daily closes of the last year match Yahoo Finance (worst 0.015%); AAPL's finished days and every JSON field are unchanged. TradingView's 6M (−63.79%) starts from the first bar's open (236.37), ours from its close (247.51) as in Phase 1, so the percentages differ while the bars are the same.

Known limit: on the day of a split, 1M–YTD stay wrong until the next 05:30 run (1D is right).

## B9 Job alert email · `done`

Sends to email and Slack. Setup and what to do: README "Deploy".

- [x] B9.1 One Cloud Monitoring log alert on `stocksense-daily`: `jsonPayload.level` is `WARN` or `ERROR`, the execution failed, or the scheduler could not start it. One filter covers "no daily bars", "AI failed" and later jobs
- [x] B9.2 Setup commands in README next to the Scheduler ones; the email address stays out of the repo
- [x] Done when: a job made to fail on purpose sends an email within 10 minutes. 14 Dec 2026: email in the inbox 41 s after the first error; the normal run after it logged nothing that matches. Not triggered for real: a warning only, a refused scheduler start

## B10 Indicator engine · `done`

Spec: `openspec/specs/indicators/spec.md`. Built in 5 PRs (#9–#13); the order there replaced the order below. Plain-language guide to every formula: artifact "คู่มือ Indicator StockSense".

`internal/indicator`: bars in, lines out; not enough data yet = null.

- [x] B10.1 Base: SMA, EMA, Wilder average (the other functions use these)
- [x] B10.2 Trend: EMA 20/50/200, Supertrend (10, 3), ADX 14
- [x] B10.3 Momentum: RSI 14, MACD (12, 26, 9)
- [x] B10.4 Volatility and volume: Bollinger (20, 2), ATR 14, 20-day average volume, session VWAP
- [x] B10.5 Daily → weekly bars (week of New York trading dates; holidays, year end)
- [x] B10.6 Catalog: id, placement, levels, compute function
- [x] B10.7 Tests: golden file per indicator from independent libraries (TA-Lib; pandas-ta-classic for Supertrend) on made-up bars, because the repo is public and Alpaca prices are not ours to republish; plus short history, flat prices, zero volume
- [x] Done when: NVDA RSI 14, EMA 50, EMA 200 and MACD for one finished day match TradingView to 2 decimals. Passed 11 Dec 2026 for NVDA and AAPL, daily and weekly; Supertrend matched pandas-ta-classic on the same prices (TradingView gives no number for it)

## B11 Indicators API · `done`

- [x] B11.1 **API gate**: contract below, agreed with Joey 15 Dec 2026. Plan: OpenSpec change `indicators-api`
- [ ] B11.2 ~~Move the "which bars belong to this range" part of `dailyCandles` into a shared function~~ Replaced (design): indicators call `Candles` for the range and pick values at its times, so times match without touching the candles code
- [x] B11.3 Service `stocks.Indicators` (daily ranges), then 1D VWAP from the cached 5-minute bars
- [x] B11.4 Handler + validation + tests (400, 404, 503, short history)
- [x] B11.5 `openapi.yaml`, Bruno `stocks/getIndicators.yml` and an invalid case
- [x] Done when: 4 indicators on 1Y in under 300 ms on the server; every `time` equals the candles `time`. Add a cache only if this fails. Result (local, real data, PR #17 + #18): 8–18 ms once the bars are fresh; times equal candles on all 5 ranges; 11 Dec values equal B10 and TradingView. No cache needed
- [ ] After v0.2.0 (released without it): check that VWAP's 04:00 start matches TradingView's VWAP on a 5-minute NVDA chart with extended hours

```
GET /api/v1/stocks/NVDA/indicators?range=1Y&indicators=ema20,rsi14,macd
200
{ "data": {
    "symbol": "NVDA", "range": "1Y", "intervalMinutes": 1440,
    "indicators": [
      { "id": "ema20", "placement": "overlay", "levels": [], "zone": null,
        "lines": [ { "name": "ema", "points": [ { "time": 1765411200, "value": 131.2 } ] } ] },
      { "id": "rsi14", "placement": "panel", "levels": [30, 70], "zone": "NEUTRAL",
        "lines": [ { "name": "rsi", "points": [ … ] } ] },
      { "id": "macd", "placement": "panel", "levels": [0], "zone": null,
        "lines": [ { "name": "macd", "points": [ … ] }, { "name": "signal", "points": [ … ] }, { "name": "histogram", "points": [ … ] } ] }
    ],
    "source": { "provider": "alpaca", "asOfTime": "2026-12-11T00:00:00Z", "delayed": false } } }
```

| Param | Rule |
|---|---|
| `range` | required: `1D`, `1M`, `6M`, `1Y`, `YTD` |
| `indicators` | required, comma separated, each id once; no other limit (the FE can show 5 overlays + 2 panels, the old limit of 6 was too low) |
| on 1M–YTD | `ema20` `ema50` `ema200` `supertrend` `bb20` (overlay) · `rsi14` `macd` `adx14` `atr14` `volumeAvg20` (panel) |
| on 1D | `vwap` only, counted from 04:00 New York (the first 1D candle) |

Errors: 400 `INVALID_PARAMETER` (`REQUIRED`, `OUT_OF_RANGE`, `INVALID_FORMAT`) · 404 `RESOURCE_NOT_FOUND` · 503 `SERVICE_UNAVAILABLE` (1D only, Alpaca down and nothing cached).
Point `value` is null while there is not enough history. The latest value is the last point. `zone`: rsi14 `OVERSOLD` / `NEUTRAL` / `OVERBOUGHT`, adx14 `WEAK` / `STRONG`, others null. Today's unfinished bar is included, like the chart.

Decided at the API gate (15 Dec 2026): query parameter `indicators`, not `ids` (says what the ids are); VWAP from 04:00, not 09:30; zones rsi14 below 30 / above 70, adx14 below 25 / from 25; points without enough history are sent with `value: null`.

Changed from the artifact draft, and why:
- `lines[]` for every indicator, not `value` for some and `macd/signal/histogram` for others → one type in OpenAPI, FE draws every line the same way, new indicators need no schema change. Supertrend = lines `up` and `down`.
- No `last`: it repeats the last point.
- VWAP on 1D only. It restarts every day, so on daily bars it is just (H+L+C)/3 and means nothing. 1H has no indicators. The FE session agrees.
- `volume` → `volumeAvg20`: volume itself is already in candles.

## B12 Signals · `done`

- [x] B12.1 **Rule table gate** (approved by Joey, 16 Dec 2026). The label is a chart signal ("สัญญาณจากกราฟ"): indicators only, no news.

  | Rule (daily bars; monthly = weekly bars with EMA 20/50 in place of 50/200) | Good | Bad |
  |---|---|---|
  | Close vs EMA 50 | above +10 | below −10 |
  | EMA 50 vs EMA 200 | above +25 | below −25 |
  | Supertrend | up +25 | down −25 |
  | MACD vs signal (value = days since the cross, when within 10 days) | above +10 | below −10 |
  | RSI 14 (value = RSI) | 50–70 +10 | 30–50 −10; above 70 or below 30 = 0 |
  | ADX 14 ≥ 25 (value = ADX) | +20 with Supertrend up | −20 with Supertrend down; under 25 = 0 |

  Score −100…+100. Label: ≥ +40 `ADD`, ≤ −40 `CAUTION`, otherwise `HOLD`. Stop-loss = last close − 2 × ATR 14.
  Trial on 12 real stocks to 11 Dec 2026: daily label changes about 16 times a year, monthly about 5. The first draft (15–20 points each, cut at ±30) changed 34 times a year; a 5-day average did not help and would no longer add up to the reasons shown.
- [x] B12.2 **API gate**: contract below (approved by Joey, 16 Dec 2026, with `points` per reason; labels and reason codes are Go constants and `enum`s in `openapi.yaml`). OpenSpec change `signals`
- [x] B12.3 `internal/signals`: finished daily bars → score, label, reasons, stop-loss. Daily from daily bars, monthly from weekly bars (current week included up to the last finished day). Only finished days count, so the signal does not move during trading
- [x] B12.4 Tests: each rule, score limits ±100, under 60 bars → null, same input → same output
- [x] B12.5 `signal` in details; then in each watchlist item (one query for the page)
- [x] B12.6 `openapi.yaml`, Bruno examples, specs `stocks` + `watchlist`
- [x] Done when: details and watchlist show the same signal for every watchlist stock; reasons match the chart lines; 20-stock watchlist load time before and after is written here and grows less than 100 ms. Measured 16 Dec 2026 (local, real data, quotes cached): 9–21 ms before, 31–64 ms after (median about 12 → 47 ms); 20 of 20 equal; reasons equal the indicators route on NVDA, META, KO

```
GET /api/v1/stocks/META      adds (real values of 11 Dec 2026 from the B12.1 trial):
"signal": {
  "asOfDate": "2026-12-11",
  "daily":   { "score": 80, "label": "ADD", "reasons": [
               { "code": "PRICE_ABOVE_EMA50",  "value": null, "points": 10 },
               { "code": "EMA50_ABOVE_EMA200", "value": null, "points": 25 },
               { "code": "SUPERTREND_UP",      "value": null, "points": 25 },
               { "code": "MACD_ABOVE_SIGNAL",  "value": null, "points": 10 },
               { "code": "RSI_STRONG",         "value": 62.5, "points": 10 },
               { "code": "TREND_WEAK",         "value": 16.5, "points": 0 } ] },
  "monthly": { "score": 10, "label": "HOLD", "reasons": [ { "code": "MACD_CROSS_DOWN", "value": 5, "points": -10 }, … ] },
  "risk":    { "stopLoss": 635.54, "atr": 25.90 } }

GET /api/v1/watchlist        each item adds (also in POST and PATCH answers):
"signal": { "asOfDate": "2026-12-11", "score": 80, "label": "ADD" }
```

`signal` null: under 60 finished days, or inactive. `monthly` null: under 50 weeks. 60–199 days: the EMA 50/200 rule is skipped (score within ±75). `reasons[].value` (FE request) is the number the Thai text needs: the RSI or ADX value, or bars since a MACD cross; null when there is none. `points` add up to `score`. Codes are listed in the OpenSpec change `signals` and `openapi.yaml`. Labels: question 4; Thai words live in the FE. No new errors; no `source` (our own data).

Changed from the artifact draft: **no `signals` table and no `compute-signals` job.** Same bars + same rules = same result, so it is computed when read. Past signals can be recomputed from 5 years of bars at any time. A table would need syncing after every rule change or split and could disagree with the chart. Add one if the load-time check fails.

## B13 AI insight · `done`

Decided with Joey 16 Dec 2026: Gemini (free tier first), news from Finnhub, the morning job writes watchlist insights, the stock page writes one on first view, the Overview list is ranked, plus one market-news insight a day.

- [x] B13.1 **API gate**: the 3 routes below
- [x] B13.2 Migrations: `ai_insights` (symbol + as_of_date = primary key; model, score, label, change_percent, importance, summary, points jsonb, news jsonb, input_tokens, output_tokens, created_at) and `market_insights` (as_of_date primary key; model, items jsonb, tokens, created_at)
- [x] B13.3 `provider/gemini.go` with Google's official Go SDK `google.golang.org/genai`: structured output, at most 5 calls at once, timeout per call. Blocked or cut-off answer = failure. News: Finnhub `company-news` and `news?category=general` through the existing client and limiter
- [x] B13.4 Prompts: only the numbers and headlines we send, Thai, no buy/sell orders. Stock: summary about 130–150 characters to start (Joey; tune after the trial), 2–3 points, at most 5 news items each with why it matters and its stance against the chart, `importance` HIGH / MEDIUM / LOW; skip news not about the company and gossip. Market: at most 5 market-wide items. Try 10 stocks on `gemini-3.5-flash-lite` and `gemini-3.8-flash` (`gemini-2.5-flash-lite` is closed to new users); results side by side in an artifact; Joey picks. **Picked `gemini-3.5-flash-lite` (Joey, 17 Dec)**: trial of 10 real stocks, 10/10 answers, about 3.6 s each (slowest 8.6 s), about 3,300 tokens in and 330 out; `gemini-3.8-flash` took about 35 s, thinks 2,400–5,000 extra tokens and its free tier allows 20 requests a day. Still to do: Flash-Lite rated 8 of 10 stocks HIGH, so narrow the importance definition (company's own earnings, guidance, lawsuit or regulation news) before the job uses it; free-tier daily limit of Flash-Lite not known yet (needs about 60 a day). **Prompt check 17 Dec 2026** (same 10 stocks, bars to 16 Dec, the code of B13 group 2, nothing stored): 10/10 answers, 1.8–2.7 s (13 s once, after one 503 and the retry); HIGH on 3 of 10 (NVDA investigation, META lawsuit, INTC China chip deal; was 8 of 10); summaries 126–158 characters. First run of the new prompt: stance wrong on TSLA and KO and Arabic letters in one summary → the AI now gives a tone and the code sets the stance; letters outside Thai and Latin reject the answer; second run had every stance right
- [x] B13.5 Job `ai-insight`, last in `worker daily`: active watchlist stocks with a signal and no row for that trading day, then the market insight → no repeat calls on weekends or reruns. A failure keeps the old insight and does not fail the run; more than half failing logs an error (B9 sends the email). No API key → skip with a log line
- [x] B13.6 `GET /api/v1/stocks/{symbol}/insight` (writes on first view when no row exists for the latest finished trading day), `GET /api/v1/insights` (ranked), `GET /api/v1/market/insight`
- [ ] B13.7 Joey puts `GEMINI_API_KEY` in Secret Manager **before** the deploy; the job and the API both need it (the stock page writes on first view). `make deploy` passes it (README "Deploy": add a new secret)
- [x] B13.8 `openapi.yaml` with enums kept equal to Go constants by a test, Bruno folders `insights/` and `market/`, new spec `insights`, `.env.example`
- [ ] Done when: after a 05:30 run every eligible watchlist stock and the market have an insight before 06:00; a stock outside the watchlist gets one on first view; the first week stays inside the free tier

```
GET /api/v1/stocks/NVDA/insight
{ "data": {
    "symbol": "NVDA", "asOfDate": "2026-12-15", "createdAt": "2026-12-15T22:31:00Z", "stale": false,
    "signal": { "score": -90, "label": "CAUTION", "previousLabel": "HOLD" },
    "changePercent": -1.8,
    "importance": "HIGH",
    "summary": "กราฟยังเป็นขาลงทั้งรายวันและรายเดือน แต่ข่าวจีนเปิดทางให้ส่งออกชิปเพิ่มเป็นข่าวดีที่ขัดกับกราฟ ควรจับตาว่าราคาจะกลับขึ้นเหนือ EMA 50 ได้ไหม",
    "points": ["ราคาอยู่ใต้ EMA 50 และ Supertrend เป็นขาลงตั้งแต่ 14 ต.ค.", "RSI 38 ยังไม่ถึงโซนขายมากเกินไป"],
    "news": [ { "headline": "China Reportedly Says Trump Is Open To More Chip Exports", "source": "Yahoo",
                "url": "https://…", "publishedAt": "2026-12-16T07:44:00Z",
                "why": "ถ้าส่งออกจีนได้อีก ยอดขายส่วนที่หายไปอาจกลับมา", "stance": "AGAINST" } ] } }
{ "data": null }   no signal yet (under 60 days), or Gemini failed and no older insight exists
```
- Latest finished trading day has a row → return it. No row → call Gemini now (timeout 20 s), save, return. Gemini fails → the newest older row with `stale: true`, else `null`.
- `stale`: a newer finished trading day exists than `asOfDate`.
- `stance` against the chart signal: `SUPPORTS` / `AGAINST` / `NEUTRAL`. `importance`: `HIGH` / `MEDIUM` / `LOW`. `previousLabel`: label of the newest earlier row, `null` if none.
- Errors as details: 400 bad symbol, 404 unknown stock.

```
GET /api/v1/insights?page=1&pageSize=10      (paging rules = watchlist)
{ "data": { "items": [
    { "symbol": "NVDA", "name": "NVIDIA Corporation", "asOfDate": "2026-12-15", "createdAt": "2026-12-15T22:31:00Z", "stale": false,
      "signal": { "score": -90, "label": "CAUTION", "previousLabel": "HOLD" }, "changePercent": -1.8,
      "importance": "HIGH", "highlights": ["LABEL_CHANGED", "HIGH_IMPORTANCE"], "summary": "…" } ],
  "page": 1, "pageSize": 10, "total": 50, "totalPages": 5 } }
```
- Active watchlist stocks with an insight (newest row each). Order: label changed from the previous row (`LABEL_CHANGED`), then `importance` HIGH (`HIGH_IMPORTANCE`), then |changePercent| ≥ 3 (`BIG_MOVE`), then |score| high to low; ties by watchlist position. `highlights` lists which rules matched, may be empty.
- Overview shows page 1. No news here; the full insight is on the stock route. Errors: 400 for bad paging.

```
GET /api/v1/market/insight
{ "data": { "asOfDate": "2026-12-15", "createdAt": "2026-12-15T22:31:00Z", "stale": false,
    "items": [ { "headline": "S&P 500 posts lowest close since April", "source": "Reuters", "url": "https://…",
                 "publishedAt": "2026-12-16T08:42:00Z", "why": "ตลาดโดยรวมยังอ่อนแรง หุ้นส่วนใหญ่ใน Watchlist จึงได้ป้ายระวัง" } ] } }
{ "data": null }   never written
```
- Written only by the morning job (one Gemini call a day), at most 5 items. No errors beyond the usual 401/500.

Changed from the first draft: `date` → `asOfDate` (trading day, so weekends are not stale); no `input_hash` (symbol + trading day prevents repeat calls); no `disclaimer` field (fixed text, FE); no price in `/insights` (FE suggested removing it from the card).

Cost: free tier during the trial (Google may use what we send: public news and chart numbers). Measured 16 Dec on `gemini-3.5-flash-lite`: a stock with 30 news items 2,481 tokens in and 483 out; the market with 40 items 2,417 in and 189 out. Paid, if ever (50 stocks × 22 trading days, prices read 16 Dec 2026): `gemini-3.5-flash-lite` ($0.30/$2.50 per million) about $2.20 a month, `gemini-3.8-flash` ($1.50/$7.50 from 1 Jan 2027) about $8.

## B14 VWAP on 1H · `done`

- [x] B14.1 Request/response to Joey (API gate), draft below; approved 18 Dec 2026
- [x] B14.2 VWAP on 1-minute bars from 04:00 New York + tests; point times equal the 1H candle times
- [x] B14.3 openapi.yaml, Bruno, tell the FE session (PR #33, 18 Dec 2026)

Draft (18 Dec 2026), only what changes in B11's route:
```
GET /api/v1/stocks/NVDA/indicators?range=1H&indicators=vwap      today: 400 OUT_OF_RANGE
{ "data": { "symbol": "NVDA", "range": "1H", "intervalMinutes": 1,
    "indicators": [ { "id": "vwap", "placement": "overlay", "levels": [], "zone": null,
        "lines": [ { "name": "vwap", "points": [ { "time": 1797537600, "value": 176.42 }, … one per 1H candle ] } ] } ],
    "source": { "provider": "alpaca", "asOfTime": "2026-12-17T20:58:00Z", "delayed": false } } }
```
- Same session VWAP as 1D, from 04:00 New York: the 1H line continues the 1D line, it does not restart at the left edge of the chart.
- Computed on 1-minute bars from 04:00 (at most 960, one Alpaca request), kept with the 1H candles for a minute.
- A 1H candle outside 04:00–20:00 (overnight) gets `value: null`, like the 1D chart that drops those bars.
- 1H takes only `vwap`; any other id stays 400 OUT_OF_RANGE. Rule: session indicators on 1H and 1D, the others on 1M–YTD.

## B15 Watchlist day line · `done`

- [x] B15.1 Request/response to Joey (API gate), draft below; approved 18 Dec 2026
- [x] B15.2 One Alpaca 5-minute request for all listed stocks, cached; `quote.sparklineDay` + tests
- [x] B15.3 openapi.yaml, Bruno, tell the FE session (F12.1–F12.3) (PR #34, 18 Dec 2026)

Draft (18 Dec 2026, from the FE talk with Joey on 16 Dec):
```
GET /api/v1/watchlist        also POST /api/v1/watchlist and PATCH /api/v1/watchlist/order
"quote": { "last": 176.1, "time": "…", "previousClose": 174.8, "changePercent": 0.74,
           "sparkline": [ … 1M daily closes, unchanged … ],
           "sparklineDay": [ 175.02, 175.4, 175.38, … ] }      0–78 numbers, oldest first
```
- Point i is the close of the 5-minute bar that starts at 09:30 + 5·i minutes New York. Regular session only, no pre-market or after-hours (Joey).
- A 5-minute slot without trades repeats the point before it; a first slot without trades uses `previousClose`. So the index is always the time.
- Full day 78 points. While the market is open the line grows from the left (data is 15 minutes old, so the first point appears about 09:50). Before that, and when closed, it is the last trading day, full.
- Half days stop at 42 points (13:00). A stock with no regular-session trade that day: `[]`.
- `quote: null` stays as today; `sparkline` (1M) is unchanged.

Cost, measured 18 Dec from Bangkok: one Alpaca 5-minute request for 20 stocks and a full day takes 1.3–1.8 s (a 1-stock request takes 0.7–1.0 s). Kept in memory per stock: today's line until the next 5-minute bar is due, a finished day for good. Built: the request runs after the latest minute bars (it needs their day), so while the market is open one `/watchlist` per 5 minutes waits for it (about 1–1.5 s); the others stay fast. Measured 18 Dec locally with 4 stocks, market closed: first call 1.09 s with all Alpaca requests, then 15–20 ms.

---

## Questions

Now (blocks B8 / B11):
1. ~~B8 first, as a bug fix on production?~~ Yes (Joey, 14 Dec 2026)
2. ~~VWAP on 1D only, no indicators on 1H?~~ Yes (Joey, 14 Dec 2026). The full B11 contract still goes through its API gate
3. ~~No `signals` table, compute on read?~~ Yes (Joey, 15 Dec 2026)

Before B12:
4. ~~Three or four labels?~~ Three: `ADD` `HOLD` `CAUTION`; the FE shows เข้าเพิ่ม / ถือ / ระวัง (the hi-fi chip's "ควรขาย" becomes "ระวัง": a warning, not a sell order) (Joey, 15 Dec 2026)

Decided 16 Dec 2026 (Joey):
- 5–7. AI model: Gemini on the free tier for the trial, not Claude; Google's Go SDK; news from Finnhub `company-news`, the label stays the chart signal.
- B14 (VWAP on 1H, raised by the FE session): talk it through after B13.

Before the v0.2.0 release:
8. Stay on Gemini's free tier in production, or pay? Decide after the trial and the first week of runs. Does not block v0.2.0: it ships on the free tier (live check #15).
