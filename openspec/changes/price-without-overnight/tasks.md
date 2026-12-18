# Tasks

Bug reported by the FE session for Joey on 18 Dec 2026. One PR.

## 1. Price without overnight trading

- [x] 1.1 Ask Alpaca for the latest bar only up to the last 19:59 bar during 20:00–04:00 New York; compare every bar to the day before its day. Verify: tests for after-hours, 19:59, the next pre-market, the end sent overnight; live check of NVDA on 17 Dec
- [ ] 1.2 Tell the FE session after the merge so it can check again
