package stocks

import (
	"math"
	"time"

	"stock-sense-api/internal/store/queries"
)

// Change is the move from a range's reference close to the latest price.
// Amount and Percent are null when there is no reference close for the range.
type Change struct {
	Range   string   `json:"range"`
	Amount  *float64 `json:"amount"`
	Percent *float64 `json:"percent"`
}

// civilDate is the New York calendar date of t, at UTC midnight like dates read from Postgres.
func civilDate(t time.Time) time.Time {
	year, month, day := t.In(newYork).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// closeBefore returns the newest close dated before cutoff; closes are sorted by date.
func closeBefore(closes []queries.DailyClosesSinceRow, cutoff time.Time) (float64, bool) {
	for index := len(closes) - 1; index >= 0; index-- {
		if closes[index].Date.Time.Before(cutoff) {
			return closes[index].Close, true
		}
	}
	return 0, false
}

// beforeOvernight moves an end that falls in overnight trading (20:00–04:00 New York) back to the
// last 19:59 bar: overnight trades are not shown, so the price and its 1D change stay on the day
// that just traded until the next pre-market opens.
func beforeOvernight(end time.Time) time.Time {
	local := end.In(newYork)
	if local.Hour() >= 4 && local.Hour() < 20 {
		return end
	}
	day := local
	if local.Hour() < 4 {
		day = local.AddDate(0, 0, -1)
	}
	return time.Date(day.Year(), day.Month(), day.Day(), 19, 59, 0, 0, newYork)
}

// monthsBack keeps month ends inside the month: 31 March minus 1 month is 28 or 29 February.
func monthsBack(date time.Time, months int) time.Time {
	earlier := date.AddDate(0, -months, 0)
	if earlier.Day() != date.Day() {
		earlier = earlier.AddDate(0, 0, -earlier.Day())
	}
	return earlier
}

// rangeCutoff is where a daily range starts: its reference close is the newest close dated before
// the cutoff (on or before the same date 1, 6 or 12 months earlier; for YTD the previous year's last close).
// Changes and candles share it so the chart starts where the % change is measured.
func rangeCutoff(rangeName string, sessionDate time.Time) time.Time {
	switch rangeName {
	case "1M":
		return monthsBack(sessionDate, 1).AddDate(0, 0, 1)
	case "6M":
		return monthsBack(sessionDate, 6).AddDate(0, 0, 1)
	case "1Y":
		return monthsBack(sessionDate, 12).AddDate(0, 0, 1)
	default: // YTD
		return time.Date(sessionDate.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	}
}

// rangeChanges lists 1D, 1M, 6M, 1Y and YTD for last, measured on sessionDate (a civil date).
func rangeChanges(closes []queries.DailyClosesSinceRow, last float64, previousClose *float64, sessionDate time.Time) []Change {
	reference := func(rangeName string) *float64 {
		if close, found := closeBefore(closes, rangeCutoff(rangeName, sessionDate)); found {
			return &close
		}
		return nil
	}
	references := []struct {
		name      string
		reference *float64
	}{
		{"1D", previousClose},
		{"1M", reference("1M")},
		{"6M", reference("6M")},
		{"1Y", reference("1Y")},
		{"YTD", reference("YTD")},
	}
	changes := make([]Change, len(references))
	for index, item := range references {
		changes[index] = Change{Range: item.name}
		if item.reference != nil && *item.reference != 0 {
			amount := round(last-*item.reference, 4)
			percent := round((last-*item.reference) / *item.reference * 100, 2)
			changes[index].Amount, changes[index].Percent = &amount, &percent
		}
	}
	return changes
}

func round(value float64, decimals int) float64 {
	scale := math.Pow(10, float64(decimals))
	return math.Round(value*scale) / scale
}
