package stocks

import (
	"context"
	"time"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/store/queries"
)

const (
	slotLength     = 5 * time.Minute
	slotsPerDay    = 78 // 09:30 to 16:00 New York
	regularMinutes = slotsPerDay * 5
)

// dayLine is one stock's day line as fetched: slot is the newest 5-minute boundary the data reached.
type dayLine struct {
	points   []float64
	slot     int64
	finished bool
}

// lineDay is the trading day of the day line: the latest bar's day from 09:35 New York (its first
// 5-minute bar is finished) to 20:00, the newest stored day on or before it overnight, the newest
// stored day before it in pre-market. Zero when there is no price at all.
func lineDay(latest *minuteBar, closes []queries.DailyClosesSinceRow) time.Time {
	if latest == nil || !latest.found {
		if len(closes) == 0 {
			return time.Time{}
		}
		return closes[len(closes)-1].Date.Time
	}
	local := latest.bar.Time.In(newYork)
	day := civilDate(local)
	minute := local.Hour()*60 + local.Minute()
	if minute >= 9*60+35 && minute < 20*60 {
		return day
	}
	if minute >= 20*60 {
		day = day.AddDate(0, 0, 1) // overnight: that day's session is over and counts
	}
	for index := len(closes) - 1; index >= 0; index-- {
		if closes[index].Date.Time.Before(day) {
			return closes[index].Date.Time
		}
	}
	return time.Time{}
}

// dayLinesOf returns the day line of each symbol: one Alpaca 5-minute request per day for the symbols
// without a current copy. A copy is current until the next 5-minute bar is due, a finished day for good.
// providerErr is an Alpaca failure; the symbols concerned get their last copy or no line.
func (service *Service) dayLinesOf(ctx context.Context, days map[string]time.Time, previousCloses map[string]float64, now time.Time) (lines map[string][]float64, providerErr error) {
	end := now.Add(-sipDelay)
	slot := end.Unix() / int64(slotLength/time.Second)
	lines = map[string][]float64{}
	missing := map[time.Time][]string{}
	for symbol, day := range days {
		if cached, found := service.dayLines.last(dayLineKey(symbol, day)); found && (cached.finished || cached.slot == slot) {
			lines[symbol] = cached.points
			continue
		}
		missing[day] = append(missing[day], symbol)
	}
	for day, symbols := range missing {
		open := time.Date(day.Year(), day.Month(), day.Day(), 9, 30, 0, 0, newYork)
		closing := open.Add(regularMinutes * time.Minute)
		until := closing
		if end.Before(closing) {
			until = end
		}
		bars, err := service.minuteBars.FiveMinuteBars(ctx, symbols, open, until)
		if err != nil {
			providerErr = err
			for _, symbol := range symbols {
				if stale, found := service.dayLines.last(dayLineKey(symbol, day)); found {
					lines[symbol] = stale.points
				}
			}
			continue
		}
		for symbol, points := range buildDayLines(bars, symbols, previousCloses, open, end) {
			lines[symbol] = points
			service.dayLines.put(dayLineKey(symbol, day), dayLine{points: points, slot: slot, finished: !end.Before(closing)}, now)
		}
	}
	return lines, providerErr
}

// buildDayLines puts each finished regular-session bar in its slot and fills slots without trades with
// the point before (the previous close for the first). The line runs to the newest slot any of the
// symbols traded in, so a half day stops at 13:00. A symbol without a regular-session trade gets [].
// shortcut: one illiquid stock alone on its day ends at its own last trade, fine for a personal watchlist.
func buildDayLines(bars map[string][]provider.Bar, symbols []string, previousCloses map[string]float64, open, end time.Time) map[string][]float64 {
	slots := 0
	bySlot := map[string]map[int]float64{}
	for _, symbol := range symbols {
		closes := map[int]float64{}
		for _, bar := range bars[symbol] {
			slot := int(bar.Time.Sub(open) / slotLength)
			if bar.Time.Before(open) || slot >= slotsPerDay || bar.Time.Add(slotLength).After(end) {
				continue // pre-market, after-hours, or not finished yet
			}
			closes[slot] = bar.Close
			slots = max(slots, slot+1)
		}
		bySlot[symbol] = closes
	}
	lines := make(map[string][]float64, len(symbols))
	for _, symbol := range symbols {
		closes := bySlot[symbol]
		points := make([]float64, 0, slots)
		if len(closes) > 0 {
			last, known := previousCloses[symbol], previousCloses[symbol] != 0
			for slot := range slots {
				if price, traded := closes[slot]; traded {
					last, known = price, true
				} else if !known { // a new listing without a previous close starts at its first trade
					for later := slot; later < slots; later++ {
						if price, traded := closes[later]; traded {
							last, known = price, true
							break
						}
					}
				}
				points = append(points, last)
			}
		}
		lines[symbol] = points
	}
	return lines
}

func dayLineKey(symbol string, day time.Time) string {
	return symbol + "|" + day.Format(time.DateOnly)
}
