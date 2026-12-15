package indicator

import "math"

// averageVolume is the usual volume of the last 20 days, to compare today's with.
func averageVolume(bars []Bar) []Line {
	volumes := make([]float64, len(bars))
	for index, bar := range bars {
		volumes[index] = bar.Volume
	}
	return []Line{{Name: "average", Values: sma(volumes, 20)}}
}

// vwap is the average price paid so far, weighted by volume. It never restarts, so pass the bars of one day.
func vwap(bars []Bar) []Line {
	values := make([]float64, len(bars))
	var paid, volume float64
	for index, bar := range bars {
		paid += (bar.High + bar.Low + bar.Close) / 3 * bar.Volume
		volume += bar.Volume
		values[index] = paid / volume
		if volume == 0 {
			values[index] = math.NaN()
		}
	}
	return []Line{{Name: "vwap", Values: values}}
}
