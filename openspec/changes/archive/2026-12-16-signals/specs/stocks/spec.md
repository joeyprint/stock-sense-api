## ADDED Requirements

### Requirement: Signal in the details
`GET /api/v1/stocks/{symbol}` SHALL include `signal: { asOfDate, daily, monthly, risk }` as defined by the `signals` capability, computed from the stored daily bars after they are refreshed for the request. `signal` SHALL be null when the stock has fewer than 60 finished days. It carries no `source` of its own.

#### Scenario: Stock with five years of bars
- **WHEN** a client calls `GET /api/v1/stocks/META`
- **THEN** the answer holds `signal` with `asOfDate`, a daily and a monthly rating with reasons, and `risk`

#### Scenario: New listing
- **WHEN** a client calls details for a stock with 30 stored days
- **THEN** the answer is 200 with `signal: null` and every other field as before
