package stocks

import (
	"context"
	"math"
	"time"

	"stock-sense-api/internal/indicator"
	"stock-sense-api/internal/signals"
	"stock-sense-api/internal/store/queries"
)

// Signals rates the stored, finished daily bars of symbols with one query. A symbol under
// 60 finished days is left out of the map. Call it after the bars were refreshed.
func (service *Service) Signals(ctx context.Context, symbols []string) (map[string]*signals.Signal, error) {
	days, err := service.DaySignals(ctx, symbols)
	if err != nil || days == nil {
		return nil, err
	}
	result := make(map[string]*signals.Signal, len(days))
	for symbol, day := range days {
		result[symbol] = day.Signal
	}
	return result, nil
}

// DaySignal is a stock's daily signal and how much the close of its day moved.
type DaySignal struct {
	Signal        *signals.Signal
	ChangePercent float64 // close of Signal.AsOfDate against the close before, 2 decimals
}

// DaySignals is Signals with each day's change; same rules for which symbols are left out.
func (service *Service) DaySignals(ctx context.Context, symbols []string) (map[string]DaySignal, error) {
	if len(symbols) == 0 {
		return nil, nil
	}
	rows, err := queries.New(service.db).DailyBarsOf(ctx, symbols)
	if err != nil {
		return nil, err
	}
	firstUnfinished := FirstUnfinishedDate(service.now())
	bySymbol := map[string][]indicator.Bar{}
	for _, row := range rows {
		if !row.Date.Time.Before(firstUnfinished) {
			continue
		}
		bySymbol[row.Symbol] = append(bySymbol[row.Symbol], indicator.Bar{Time: row.Date.Time,
			Open: row.Open, High: row.High, Low: row.Low, Close: row.Close, Volume: float64(row.Volume)})
	}
	result := map[string]DaySignal{}
	for symbol, bars := range bySymbol {
		if signal := signals.Compute(bars); signal != nil { // 60+ bars, so the day before exists
			last, before := bars[len(bars)-1].Close, bars[len(bars)-2].Close
			result[symbol] = DaySignal{Signal: signal, ChangePercent: math.Round((last/before-1)*10000) / 100}
		}
	}
	return result, nil
}

// DaySignal refreshes symbol's daily bars (sharing the once-a-minute cache with details), then rates
// them. found is false under 60 finished days. A refresh failure comes back in providerErr and the
// stored bars are used.
func (service *Service) DaySignal(ctx context.Context, symbol string) (day DaySignal, found bool, providerErr, err error) {
	providerErr, err = service.refreshDailyBars(ctx, symbol, service.now())
	if err != nil {
		return DaySignal{}, false, providerErr, err
	}
	days, err := service.DaySignals(ctx, []string{symbol})
	day, found = days[symbol]
	return day, found, providerErr, err
}

// FirstUnfinishedDate: the bar of New York day D is final from 16:15 that day (close plus the SIP delay),
// as stored dates are (midnight UTC). shortcut: early-close days still wait until 16:15, and a forming bar
// whose refresh failed after 16:15 counts as final until the 05:30 job rewrites it; fine for a daily signal.
func FirstUnfinishedDate(now time.Time) time.Time {
	today := civilDate(now)
	local := now.In(newYork)
	if local.Hour()*60+local.Minute() >= 16*60+int(sipDelay/time.Minute) {
		return today.AddDate(0, 0, 1)
	}
	return today
}
