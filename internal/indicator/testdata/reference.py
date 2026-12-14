"""Builds reference.json: made-up bars and the indicator values other libraries give for them.

Run it again only to add an indicator:
    python3 -m venv /tmp/ta && /tmp/ta/bin/pip install TA-Lib==0.8.4 pandas-ta-classic==0.9.0
    /tmp/ta/bin/python reference.py > reference.json
"""
import json
import random

import numpy as np
import pandas as pd
import pandas_ta_classic as pta
import talib

random.seed(7)
price, rows = 100.0, []
for _ in range(500):
    opened = price * (1 + random.gauss(0, 0.005))
    price *= 1 + random.gauss(0.0005, 0.02)
    high = max(opened, price) * (1 + random.random() * 0.01)
    low = min(opened, price) * (1 - random.random() * 0.01)
    rows.append([round(v, 4) for v in (opened, high, low, price)] + [random.randint(1_000_000, 9_000_000)])
opens, highs, lows, closes, volumes = (np.array(column, dtype=float) for column in zip(*rows))

macd, signal, histogram = talib.MACD(closes, 12, 26, 9)
upper, middle, lower = talib.BBANDS(closes, 20, 2, 2)
minutes = pd.date_range("2026-01-05 04:00", periods=len(closes), freq="min")  # one day, so VWAP never restarts
frame = pd.DataFrame({"high": highs, "low": lows, "close": closes, "volume": volumes}, index=minutes)
supertrend = pta.supertrend(frame.high, frame.low, frame.close, length=10, multiplier=3)

expected = {
    "ema20": {"ema": talib.EMA(closes, 20)},
    "ema50": {"ema": talib.EMA(closes, 50)},
    "ema200": {"ema": talib.EMA(closes, 200)},
    "supertrend": {"up": supertrend["SUPERTl_10_3.0"], "down": supertrend["SUPERTs_10_3.0"]},
    "bb20": {"upper": upper, "middle": middle, "lower": lower},
    "rsi14": {"rsi": talib.RSI(closes, 14)},
    "macd": {"macd": macd, "signal": signal, "histogram": histogram},
    "adx14": {"adx": talib.ADX(highs, lows, closes, 14)},
    "atr14": {"atr": talib.ATR(highs, lows, closes, 14)},
    "volumeAvg20": {"average": talib.SMA(volumes, 20)},
    "vwap": {"vwap": pta.vwap(frame.high, frame.low, frame.close, frame.volume)},
}


def plain(values):
    return [None if np.isnan(value) else round(float(value), 6) for value in values]


print(json.dumps({
    "bars": rows,
    "expected": {name: {line: plain(values) for line, values in lines.items()} for name, lines in expected.items()},
}, separators=(",", ":")))
