# indicators Specification

## Purpose

Computes technical indicators (trend, momentum, volatility, volume) from price bars, with the same results as TradingView's default settings. Charts, signals and AI insights all use these values.

## Requirements

### Requirement: Indicator values
The system SHALL compute EMA 20, EMA 50, EMA 200, Supertrend (10, 3), Bollinger Bands (20, 2), RSI 14, MACD (12, 26, 9), ADX 14, ATR 14, 20-day average volume and VWAP with TradingView's default formulas. On 5 years of daily bars, the latest finished day's EMA, RSI, MACD, ADX, ATR and Bollinger values SHALL equal TradingView's to 2 decimals when both use the same prices.

#### Scenario: Same day as TradingView
- **WHEN** RSI 14, EMA 50, EMA 200 and MACD are computed for NVDA up to 11 Dec 2026
- **THEN** they are 32.60, 172.88, 193.18 and −15.17, as on TradingView

#### Scenario: Supertrend changes direction
- **WHEN** the close falls below the Supertrend `up` line
- **THEN** that day has a value on the `down` line and none on the `up` line

### Requirement: One value per bar
Every line SHALL have exactly one entry per input bar, in the same order. A bar without enough history before it SHALL have no value, never 0 or a guess.

#### Scenario: Young listing
- **WHEN** a stock has 60 daily bars
- **THEN** EMA 50 has no value for the first 49 bars and a value from the 50th, and EMA 200 has 60 entries without a value

#### Scenario: No bars
- **WHEN** there are no bars
- **THEN** every line is empty and nothing fails

### Requirement: Bars without movement
Bars with the same price every day or no volume SHALL never give an infinite or invalid value.

#### Scenario: Price does not move
- **WHEN** 60 bars all have the same open, high, low and close
- **THEN** RSI is 50, ADX and ATR are 0, and both Bollinger bands equal the price

#### Scenario: No volume yet
- **WHEN** the first bars of a day have zero volume
- **THEN** VWAP has no value until a bar has volume

### Requirement: Weekly bars
Daily bars SHALL be joined by calendar week, Monday to Friday, of their New York trading date: first open, highest high, lowest low, last close, summed volume. The newest week may be unfinished.

#### Scenario: Holiday on Monday
- **WHEN** a week has four trading days because Monday is a holiday
- **THEN** it is one weekly bar that opens with Tuesday's open

#### Scenario: Week across the new year
- **WHEN** a week has days in December and January
- **THEN** it is one weekly bar
