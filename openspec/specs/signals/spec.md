# signals Specification

## Purpose

The chart signal shown on the stock page and each watchlist item: a score from fixed indicator rules on finished daily bars (daily) and weekly bars (monthly), its label, the reasons behind every point, and a stop-loss. Indicators only, no news; computed when read, never stored.

## Requirements

### Requirement: Score from fixed rules
A rating SHALL be the sum of these rules on the latest finished bar, from −100 to +100:

| Rule | Good | Bad |
|---|---|---|
| Close vs the fast EMA | above +10 | below −10 |
| Fast EMA vs the slow EMA | above +25 | below −25 |
| Supertrend (10, 3) | up +25 | down −25 |
| MACD (12, 26, 9) vs its signal line | above +10 | below −10 |
| RSI 14 | 50–70 +10 | 30–50 −10; above 70 or below 30: 0 |
| ADX 14 at 25 or more | +20 with Supertrend up | −20 with Supertrend down; under 25: 0 |

#### Scenario: Every rule good
- **WHEN** the close is above EMA 50, EMA 50 above EMA 200, Supertrend up, MACD above its signal, RSI 62 and ADX 30
- **THEN** the daily score is +100

#### Scenario: Hot RSI
- **WHEN** RSI 14 is 75
- **THEN** the RSI rule adds 0 points

### Requirement: Daily and monthly ratings
The daily rating SHALL use daily bars with EMA 50 (fast) and EMA 200 (slow). The monthly rating SHALL use weekly bars with EMA 20 (fast) and EMA 50 (slow). The same bars SHALL always give the same rating.

#### Scenario: Same input
- **WHEN** the signal is computed twice from the same bars
- **THEN** both results are equal

### Requirement: Label from the score
The label SHALL be `ADD` when the score is +40 or more, `CAUTION` when it is −40 or less, and `HOLD` otherwise.

#### Scenario: Edges
- **WHEN** scores are 40, 39, −39 and −40
- **THEN** the labels are `ADD`, `HOLD`, `HOLD` and `CAUTION`

### Requirement: Reasons explain every point
Each rating SHALL list one reason per rule that applied, in the rule order above, as `{ code, value, points }`, and the reasons' points SHALL add up to the score.

#### Scenario: Points add up
- **WHEN** a daily rating has score 80
- **THEN** its reasons' points add up to 80

### Requirement: Trend reason codes
The trend rules SHALL use these codes, all with value null:
- `PRICE_ABOVE_EMA50` / `PRICE_BELOW_EMA50` (monthly: `PRICE_ABOVE_EMA20` / `PRICE_BELOW_EMA20`)
- `EMA50_ABOVE_EMA200` / `EMA50_BELOW_EMA200` (monthly: `EMA20_ABOVE_EMA50` / `EMA20_BELOW_EMA50`)
- `SUPERTREND_UP` / `SUPERTREND_DOWN`

#### Scenario: Monthly codes
- **WHEN** the weekly close is above EMA 20
- **THEN** the monthly reasons hold `PRICE_ABOVE_EMA20`

### Requirement: Momentum and strength reason codes
The other rules SHALL use these codes:
- `MACD_CROSS_UP` / `MACD_CROSS_DOWN` when MACD crossed its signal line within the last 10 bars, value = bars since the cross (0 = on the latest bar); otherwise `MACD_ABOVE_SIGNAL` / `MACD_BELOW_SIGNAL`, value null
- `RSI_HOT` (above 70), `RSI_STRONG` (50–70), `RSI_WEAK` (30–50), `RSI_OVERSOLD` (below 30), value = RSI
- `TREND_STRONG` (ADX 25 or more), `TREND_WEAK`, value = ADX

#### Scenario: Recent MACD cross
- **WHEN** MACD moved above its signal line 2 daily bars before the latest one
- **THEN** the daily reasons hold `{ code: "MACD_CROSS_UP", value: 2, points: 10 }`

### Requirement: Only finished days count
The signal SHALL use only finished daily bars: the bar of a New York trading day counts from 16:15 New York that day (close plus the 15-minute SIP delay). `asOfDate` SHALL be the date of the latest finished bar. Weekly bars SHALL be built from the finished daily bars, so the current week counts up to its last finished day.

#### Scenario: During trading
- **WHEN** the signal is read at 11:00 New York on a trading day
- **THEN** `asOfDate` is the previous trading day and the signal does not change until 16:15

### Requirement: Enough history
The signal SHALL be null with fewer than 60 finished days. The monthly rating SHALL be null with fewer than 50 weekly bars. With fewer than 200 finished days the EMA 50 vs EMA 200 rule SHALL be skipped and left out of the reasons, so the daily score stays within ±75.

#### Scenario: New listing
- **WHEN** a stock has 59 finished days
- **THEN** its signal is null

#### Scenario: One year of history
- **WHEN** a stock has 120 finished days
- **THEN** it has a daily rating without an EMA 50 vs EMA 200 reason, and its monthly rating is null

### Requirement: Stop-loss
`risk` SHALL be `{ stopLoss, atr }`: `atr` is ATR 14 of the finished daily bars and `stopLoss` is the latest finished close minus 2 × ATR, both rounded to 2 decimals.

#### Scenario: Stop-loss
- **WHEN** the latest finished close is 687.34 and ATR 14 is 25.90
- **THEN** `risk` is `{ stopLoss: 635.54, atr: 25.90 }`
