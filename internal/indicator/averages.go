package indicator

import "math"

// sma is the simple average of the last length values.
func sma(values []float64, length int) []float64 {
	averages := make([]float64, len(values))
	for index := range values {
		if index+1 < length {
			averages[index] = math.NaN()
			continue
		}
		averages[index] = mean(values[index+1-length : index+1])
	}
	return averages
}

// ema is the exponential average: the newest value weighs 2/(length+1).
func ema(values []float64, length int) []float64 {
	return smooth(values, length, 2/float64(length+1))
}

// wilder is the slower average that RSI, ATR and ADX use: the newest value weighs 1/length.
func wilder(values []float64, length int) []float64 {
	return smooth(values, length, 1/float64(length))
}

// smooth starts with the simple average of the first length values, then moves by weight towards each
// new value. Leading NaNs are skipped, so the output of one average can go into another.
func smooth(values []float64, length int, weight float64) []float64 {
	averages := make([]float64, len(values))
	start := 0
	for start < len(values) && math.IsNaN(values[start]) {
		start++
	}
	firstAverage := start + length - 1
	for index := range values {
		switch {
		case index < firstAverage:
			averages[index] = math.NaN()
		case index == firstAverage:
			averages[index] = mean(values[start : index+1])
		default:
			averages[index] = averages[index-1] + weight*(values[index]-averages[index-1])
		}
	}
	return averages
}

func mean(values []float64) float64 {
	sum := 0.0
	for _, value := range values {
		sum += value
	}
	return sum / float64(len(values))
}
