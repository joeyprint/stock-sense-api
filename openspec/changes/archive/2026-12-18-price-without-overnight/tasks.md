# Tasks

Bug reported by the FE session for Joey on 18 Dec 2026; design A approved by Joey the same day. One PR.

## 1. Header price like the Dime app

- [x] 1.1 Ask Alpaca for the latest bar only up to the last 19:59 bar during 20:00–04:00 New York. Verify: test of the end sent overnight
- [x] 1.2 Outside 09:30–16:00 the header is the official close and the trade goes in `extended` (details and watchlist quotes); `source.asOfTime` the newest trade shown. Verify: tests for regular, after-hours, overnight, no after-hours trade, pre-market, Monday pre-market, no stored close yet; live check of NVDA
- [x] 1.3 `1D` candles and the daily ranges follow the header's day in pre-market. Verify: tests for pre-market, the open, a listing not yet open
- [x] 1.4 `openapi.yaml` (`Extended` schema, descriptions, examples) and Bruno docs
- [x] 1.5 Tell the FE session after the merge so it can build the extended line and show only the regular session of the `1D` chart
