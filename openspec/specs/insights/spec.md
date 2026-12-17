# insights Specification

## Purpose

Short Thai AI notes (Gemini) on a stock's chart signal and its recent Finnhub news, per stock and trading day, a ranked list for the watchlist, and one market-wide news note a day. Facts come from our data and Finnhub, never from the AI; a failed AI call never breaks a page or the daily job.

## Requirements

### Requirement: Stock insight content
A stock insight SHALL hold `symbol`, `asOfDate` (the trading day of its signal), `createdAt`, `signal: { score, label, previousLabel }`, `changePercent` (that day's close against the previous close), `importance` (`HIGH`, `MEDIUM` or `LOW`), `summary`, 2–3 `points` and at most 5 `news` items. Each news item SHALL hold `headline`, `source`, `url`, `publishedAt`, `why` and `stance` (`SUPPORTS`, `AGAINST` or `NEUTRAL`, against the chart direction).

#### Scenario: Good news on a falling chart
- **WHEN** the label is `CAUTION` and a picked item says demand for the company's chips is rising
- **THEN** that item has `stance: AGAINST`

### Requirement: Previous label
`previousLabel` SHALL be the label of the newest earlier insight of the stock, null when none exists.

#### Scenario: First insight of a stock
- **WHEN** NVDA gets its first insight
- **THEN** `previousLabel` is null

#### Scenario: Label went down
- **WHEN** NVDA's previous insight had `HOLD` and today's signal is `CAUTION`
- **THEN** the insight has `label: CAUTION` and `previousLabel: HOLD`

### Requirement: Facts come from our data
`score` and `label` SHALL come from the daily signal, never from the AI. `headline`, `source`, `url` and `publishedAt` SHALL come from the Finnhub item the AI picked by its id; an id outside the list sent SHALL be dropped. Importance, stance and highlight values SHALL be Go constants listed as the same `enum`s in `openapi.yaml`.

#### Scenario: AI picks a news id that was not sent
- **WHEN** the answer lists news ids 3 and 41 and only 30 items were sent
- **THEN** the stored insight has one news item, the one with id 3, with Finnhub's headline, source, url and time

#### Scenario: AI answer outside the allowed values
- **WHEN** the answer has importance `URGENT` or no summary
- **THEN** the call counts as failed and nothing is stored

### Requirement: One insight per stock and trading day
The system SHALL store at most one insight per stock and trading day and SHALL NOT call the AI for a stock and trading day that already has one.

#### Scenario: Job runs twice on a Saturday
- **WHEN** the morning job runs on Saturday and again on Sunday, and Friday's insights exist
- **THEN** no AI call is made for watchlist stocks

### Requirement: Stock insight route
`GET /api/v1/stocks/{symbol}/insight` SHALL return the stock's insight for its latest finished trading day. When none is stored, it SHALL write one now, waiting at most 20 seconds for the AI, store it and return it. `data` SHALL be null when the stock has no signal (under 60 finished days). It SHALL answer 400 for an invalid symbol and 404 for an unknown stock, like details. The answer carries no `source`.

#### Scenario: Watchlist stock after the morning job
- **WHEN** a client calls `GET /api/v1/stocks/NVDA/insight` at 08:00 Bangkok and the job wrote NVDA's insight at 05:31
- **THEN** the answer is that insight with `stale: false` and no AI call is made

#### Scenario: Stock outside the watchlist, first view
- **WHEN** a client calls the route for KO, which has a signal and no stored insight
- **THEN** the AI writes one, it is stored, and the answer holds it with `stale: false`

#### Scenario: New listing
- **WHEN** the stock has 30 stored days
- **THEN** the answer is 200 with `data: null` and no AI call is made

### Requirement: Stale insight
`stale` SHALL be true when a newer finished trading day exists than the insight's `asOfDate`. When writing the stock route's insight fails, the route SHALL return the newest older insight with `stale: true`, or `data: null` when none exists.

#### Scenario: AI down
- **WHEN** writing fails and KO has an insight from two trading days earlier
- **THEN** the answer is that insight with `stale: true`

#### Scenario: AI down, nothing stored
- **WHEN** writing fails and KO has no insight at all
- **THEN** the answer is 200 with `data: null`

### Requirement: Ranked watchlist insights
`GET /api/v1/insights?page=&pageSize=` SHALL list the newest insight of each active watchlist stock that has one, without news, each with `name`, `stale` and `highlights`. Items SHALL be ordered by: label changed from `previousLabel` (`LABEL_CHANGED`), then `importance` `HIGH` (`HIGH_IMPORTANCE`), then |`changePercent`| ≥ 3 (`BIG_MOVE`), then |`score`| high to low, ties by watchlist position. `highlights` SHALL list the rules an item matches, possibly none.

#### Scenario: Label changed beats importance
- **WHEN** NVDA went `HOLD` → `CAUTION` with importance `MEDIUM` and META kept `ADD` with importance `HIGH`
- **THEN** NVDA comes first with `highlights: ["LABEL_CHANGED"]` and META second with `["HIGH_IMPORTANCE"]`

#### Scenario: Stock without an insight
- **WHEN** a watchlist stock has under 60 days of bars
- **THEN** it is not listed and `total` does not count it

### Requirement: Insight paging
`GET /api/v1/insights` SHALL page like the watchlist list: `page` from 1, `pageSize` 1–50 with default 10, and `page`, `pageSize`, `total`, `totalPages` in the answer; bad paging answers 400.

#### Scenario: Second page
- **WHEN** 23 stocks have insights and a client asks `page=3&pageSize=10`
- **THEN** the answer holds 3 items with `total: 23` and `totalPages: 3`

#### Scenario: Bad page size
- **WHEN** a client asks `pageSize=51`
- **THEN** the answer is 400 with the invalid-parameters error

### Requirement: Market insight
The morning job SHALL write one market insight per trading day from Finnhub general news: at most 5 items, each with `headline`, `source`, `url`, `publishedAt` from Finnhub and a Thai `why` from the AI. `GET /api/v1/market/insight` SHALL return the newest one with `asOfDate`, `createdAt` and `stale`, or `data: null` when none was ever written. The route SHALL NOT call the AI.

#### Scenario: First deploy, before the job ran
- **WHEN** a client calls `GET /api/v1/market/insight` and no market insight exists
- **THEN** the answer is 200 with `data: null`

### Requirement: AI insight job
`go run ./cmd/worker ai-insight` SHALL write the missing insights of active watchlist stocks with a signal, for their latest finished trading day, then the market insight. At most 5 AI calls SHALL run at once. A failed stock or market call SHALL be logged and SHALL NOT fail the job; when more than half of the calls fail it SHALL log an error. Without `GEMINI_API_KEY` it SHALL log a warning and do nothing.

#### Scenario: One stock fails
- **WHEN** the AI fails for 1 of 20 stocks
- **THEN** 19 insights and the market insight are stored, the failure is logged, and the job exits 0

#### Scenario: AI down for the whole run
- **WHEN** every call fails
- **THEN** the job logs an error (B9 sends the email) and exits 0
