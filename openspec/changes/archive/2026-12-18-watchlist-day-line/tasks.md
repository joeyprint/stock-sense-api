# Tasks

API contract approved by Joey on 18 Dec 2026 (B15.1, PR #32). One PR.

## 1. Day line

- [x] 1.1 `Alpaca.FiveMinuteBars` for many symbols in one request; `quote.sparklineDay` built from finished regular-session bars, kept until the next 5-minute bar (a finished day for good). Verify: tests for gaps, the first slot, half days, pre-market and overnight days, one request for a finished day
- [x] 1.2 openapi.yaml (Quote schema, examples), Bruno, live check of `/watchlist` timing
- [x] 1.3 Tell the FE session after the merge (F12.1–F12.3)
