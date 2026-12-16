package stocks

import (
	"context"
	"time"

	"stock-sense-api/internal/indicator"
	"stock-sense-api/internal/signals"
	"stock-sense-api/internal/store/queries"
)

// Signals rates the stored, finished daily bars of symbols with one query. A symbol under
// 60 finished days is left out of the map. Call it after the bars were refreshed.
func (service *Service) Signals(ctx context.Context, symbols []string) (map[string]*signals.Signal, error) {
	if len(symbols) == 0 {
		return nil, nil
	}
	rows, err := queries.New(service.db).DailyBarsOf(ctx, symbols)
	if err != nil {
		return nil, err
	}
	firstUnfinished := firstUnfinishedDate(service.now())
	bySymbol := map[string][]indicator.Bar{}
	for _, row := range rows {
		if !row.Date.Time.Before(firstUnfinished) {
			continue
		}
		bySymbol[row.Symbol] = append(bySymbol[row.Symbol], indicator.Bar{Time: row.Date.Time,
			Open: row.Open, High: row.High, Low: row.Low, Close: row.Close, Volume: float64(row.Volume)})
	}
	result := map[string]*signals.Signal{}
	for symbol, bars := range bySymbol {
		if signal := signals.Compute(bars); signal != nil {
			result[symbol] = signal
		}
	}
	return result, nil
}

// firstUnfinishedDate: the bar of New York day D is final from 16:15 that day (close plus the SIP delay),
// as stored dates are (midnight UTC). shortcut: early-close days still wait until 16:15, and a forming bar
// whose refresh failed after 16:15 counts as final until the 05:30 job rewrites it; fine for a daily signal.
func firstUnfinishedDate(now time.Time) time.Time {
	today := civilDate(now)
	local := now.In(newYork)
	if local.Hour()*60+local.Minute() >= 16*60+int(sipDelay/time.Minute) {
		return today.AddDate(0, 0, 1)
	}
	return today
}
