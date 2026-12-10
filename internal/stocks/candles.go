package stocks

import (
	"time"

	"stock-sense-api/internal/provider"
)

// latestHour keeps the bars of the 60 minutes ending at the newest bar (1H), in any session.
func latestHour(bars []provider.Bar) []provider.Bar {
	if len(bars) == 0 {
		return nil
	}
	cutoff := bars[len(bars)-1].Time.Add(-time.Hour)
	for index, bar := range bars {
		if bar.Time.After(cutoff) {
			return bars[index:]
		}
	}
	return nil
}

// latestSessionDay keeps the bars between 04:00 and 20:00 New York (pre-market, regular, after-hours)
// of the newest day that has any (1D). Overnight bars are dropped, so after 20:00 and over weekends
// and holidays the chart shows the last full day. bars must be sorted oldest first.
func latestSessionDay(bars []provider.Bar) []provider.Bar {
	var day []provider.Bar
	var dayDate time.Time
	for _, bar := range bars {
		local := bar.Time.In(newYork)
		if local.Hour() < 4 || local.Hour() >= 20 {
			continue
		}
		if date := civilDate(local); !date.Equal(dayDate) {
			day, dayDate = nil, date
		}
		day = append(day, bar)
	}
	return day
}
