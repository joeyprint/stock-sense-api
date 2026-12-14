package indicator

import "math"

// bollinger puts a band 2 standard deviations above and below the 20-day average:
// the more the price swings, the wider the bands.
func bollinger(bars []Bar) []Line {
	const length, width = 20, 2
	prices := closes(bars)
	middle := sma(prices, length)
	upper, lower := make([]float64, len(bars)), make([]float64, len(bars))
	for index, average := range middle {
		if math.IsNaN(average) {
			upper[index], lower[index] = math.NaN(), math.NaN()
			continue
		}
		squares := 0.0
		for _, price := range prices[index+1-length : index+1] {
			squares += (price - average) * (price - average)
		}
		deviation := math.Sqrt(squares / length)
		upper[index], lower[index] = average+width*deviation, average-width*deviation
	}
	return []Line{{Name: "upper", Values: upper}, {Name: "middle", Values: middle}, {Name: "lower", Values: lower}}
}
