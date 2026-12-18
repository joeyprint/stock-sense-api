## Why

The 1H chart has no indicators, so VWAP disappears when the user zooms from 1D to 1H. The FE already asks for `vwap` on 1H and handles the 400. Plan step B14, contract approved by Joey on 18 Dec 2026 (PR #32).

## What Changes

- `GET /api/v1/stocks/{symbol}/indicators?range=1H&indicators=vwap` answers 200 instead of 400: one `vwap` point per 1H candle, `intervalMinutes: 1`.
- The value is the session VWAP from 04:00 New York on 1-minute bars, so the 1H line continues the 1D line. Candles outside 04:00–20:00 get `value: null`.
- 1H takes only `vwap`; other ids stay 400 `OUT_OF_RANGE`.

## Capabilities

### New Capabilities

### Modified Capabilities
- `indicators`: range 1H accepts `vwap`.

## Impact

- `internal/stocks/indicators.go` (1H history: one cached Alpaca 1-minute request from 04:00), `internal/httpapi/stocks.go` (range rule and message), `openapi.yaml`, Bruno `stocks/`.
- No new route, table or dependency.
