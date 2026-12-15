package indicator

import "math"

// rsi compares the average gain with the average loss: 0 = only losses, 100 = only gains.
func rsi(bars []Bar) []Line {
	const length = 14
	gains, losses := make([]float64, len(bars)), make([]float64, len(bars))
	for index := range bars {
		if index == 0 {
			gains[0], losses[0] = math.NaN(), math.NaN() // the first bar has no change
			continue
		}
		change := bars[index].Close - bars[index-1].Close
		gains[index], losses[index] = max(change, 0), max(-change, 0)
	}
	averageGains, averageLosses := wilder(gains, length), wilder(losses, length)
	values := make([]float64, len(bars))
	for index := range values {
		gain, loss := averageGains[index], averageLosses[index]
		values[index] = 100 * gain / (gain + loss)
		if gain+loss == 0 {
			values[index] = 50 // the price never moved: neither strong nor weak
		}
	}
	return []Line{{Name: "rsi", Values: values}}
}

// macd is how far the fast average is from the slow one; signal is the average of that distance.
func macd(bars []Bar) []Line {
	prices := closes(bars)
	distance := subtract(ema(prices, 12), ema(prices, 26))
	signal := ema(distance, 9)
	return []Line{
		{Name: "macd", Values: distance},
		{Name: "signal", Values: signal},
		{Name: "histogram", Values: subtract(distance, signal)},
	}
}

func subtract(left, right []float64) []float64 {
	differences := make([]float64, len(left))
	for index := range left {
		differences[index] = left[index] - right[index]
	}
	return differences
}
