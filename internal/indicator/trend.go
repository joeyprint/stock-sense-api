package indicator

import "math"

// atr is the average size of a day's move, gaps included.
func atr(bars []Bar, length int) []float64 {
	ranges := make([]float64, len(bars))
	for index, bar := range bars {
		ranges[index] = bar.High - bar.Low
		if index > 0 {
			previousClose := bars[index-1].Close
			ranges[index] = max(ranges[index], math.Abs(bar.High-previousClose), math.Abs(bar.Low-previousClose))
		}
	}
	return wilder(ranges, length)
}

func atr14(bars []Bar) []Line {
	return []Line{{Name: "atr", Values: atr(bars, 14)}}
}

// adx tells how strong a trend is, not its direction: it averages how one-sided the daily moves are.
func adx(bars []Bar) []Line {
	const length = 14
	ups, downs := make([]float64, len(bars)), make([]float64, len(bars))
	for index := range bars {
		if index == 0 {
			ups[0], downs[0] = math.NaN(), math.NaN() // the first bar has no move
			continue
		}
		up := bars[index].High - bars[index-1].High
		down := bars[index-1].Low - bars[index].Low
		// A day counts for one side only: the one that moved further.
		if up > down {
			ups[index] = max(up, 0)
		} else if down > up {
			downs[index] = max(down, 0)
		}
	}
	averageUps, averageDowns := wilder(ups, length), wilder(downs, length)
	oneSided := make([]float64, len(bars))
	for index := range oneSided {
		up, down := averageUps[index], averageDowns[index]
		// The textbook first divides both by ATR; it cancels out in this ratio.
		oneSided[index] = 100 * math.Abs(up-down) / (up + down)
		if up+down == 0 {
			oneSided[index] = 0
		}
	}
	return []Line{{Name: "adx", Values: wilder(oneSided, length)}}
}

// supertrend draws a stop line 3 ATR away from the price. In an up trend the line is below the price and only
// rises; a close below it turns the trend, and the line continues above the price and only falls.
// Each bar has a value on one of the two lines.
func supertrend(bars []Bar) []Line {
	const length, distance = 10, 3
	averageRanges := atr(bars, length)
	up, down := make([]float64, len(bars)), make([]float64, len(bars))
	var lower, upper float64
	rising := false
	for index, bar := range bars {
		up[index], down[index] = math.NaN(), math.NaN()
		if math.IsNaN(averageRanges[index]) {
			continue
		}
		middle := (bar.High + bar.Low) / 2
		newLower, newUpper := middle-distance*averageRanges[index], middle+distance*averageRanges[index]
		if index >= length { // from the second value on, a line only moves towards the price until a close crosses it
			previousClose := bars[index-1].Close
			if newLower < lower && previousClose >= lower {
				newLower = lower
			}
			if newUpper > upper && previousClose <= upper {
				newUpper = upper
			}
		}
		lower, upper = newLower, newUpper
		if rising {
			rising = bar.Close >= lower
		} else {
			rising = bar.Close > upper
		}
		if rising {
			up[index] = lower
		} else {
			down[index] = upper
		}
	}
	return []Line{{Name: "up", Values: up}, {Name: "down", Values: down}}
}
