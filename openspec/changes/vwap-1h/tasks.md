# Tasks

API contract approved by Joey on 18 Dec 2026 (B14.1, PR #32). One PR.

## 1. VWAP on 1H

- [x] 1.1 Service: 1H history = 1-minute bars from 04:00 New York of the newest 1H candle inside 04:00–20:00 to that candle, one Alpaca request cached a minute with the 1H candles, stale copy when Alpaca fails. Verify: test that values are the session VWAP from 04:00 and overnight candles are null
- [x] 1.2 Handler: 1H accepts session indicators; message lists `1H, 1D: vwap`. Verify: 200 for vwap, 400 for rsi14 on 1H
- [ ] 1.3 openapi.yaml (range description, example), Bruno request, tell the FE session
