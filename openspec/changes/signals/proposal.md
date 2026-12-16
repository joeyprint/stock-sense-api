# Proposal

## Why

The stock page and the watchlist show a signal card and chip (hi-fi J8, FE step F8): a score, a label and the reasons behind it, plus a stop-loss. B10 computes every indicator; nothing turns them into a signal yet.

## What Changes

- New pure package `internal/signals`: finished daily bars → daily signal, monthly signal (weekly bars), risk. Rule table approved by Joey on 16 Dec 2026 (B12.1, `docs/PLAN-PHASE2.md`). It is a chart signal: indicators only, no news.
- `GET /api/v1/stocks/{symbol}` gains `signal: { asOfDate, daily, monthly, risk }`. Each rating is `{ score, label, reasons }`, each reason `{ code, value, points }`.
- `GET /api/v1/watchlist` items gain `signal: { asOfDate, score, label }` (the daily rating), also in the POST and PATCH answers.
- Labels `ADD`, `HOLD`, `CAUTION` (Joey, 15 Dec 2026); the FE shows เข้าเพิ่ม / ถือ / ระวัง. Labels and reason codes are Go constants and `enum`s in `openapi.yaml`.
- `points` per reason (Joey, 16 Dec 2026): they add up to `score`, so the FE never copies the rule table.
- Computed when read: no `signals` table, no job (Joey, 15 Dec 2026). API contract agreed on 16 Dec 2026 (B12.2).

## Capabilities

### New Capabilities

- `signals`: the rules that turn bars into a score, label, reasons and stop-loss.

### Modified Capabilities

- `stocks`: details carry the signal.
- `watchlist`: each item carries the daily signal.

## Impact

- Code: new `internal/signals`; `internal/stocks` (details, one bulk bar query), `internal/watchlist` (items), one new sqlc query, `openapi.yaml`, Bruno examples.
- No migration, no new dependency, no new provider call.
- Watchlist load reads all stored bars of the page's stocks; the done-when check limits the added time for 20 stocks to 100 ms.
- Not released on its own: Phase 2 ships once as v0.2.0 after B13.
