## ADDED Requirements

### Requirement: Signal per item
Each watchlist item SHALL include `signal: { asOfDate, score, label }`, equal to `signal.asOfDate` and `signal.daily` of `GET /api/v1/stocks/{symbol}` for the same stock at the same time. It SHALL be null for inactive stocks and stocks with fewer than 60 finished days. The answers of `GET`, `POST` and `PATCH` on the watchlist SHALL all carry it, and one page SHALL read its bars in one query.

#### Scenario: Same signal on both screens
- **WHEN** a client loads the watchlist and then the details of a stock in it
- **THEN** the item's `score` and `label` equal the details' `signal.daily` score and label

#### Scenario: Inactive stock
- **WHEN** a listed stock is inactive
- **THEN** its item has `signal: null`
