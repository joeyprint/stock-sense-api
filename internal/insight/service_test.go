package insight

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/genai"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/signals"
	"stock-sense-api/internal/stocks"
	"stock-sense-api/internal/store/storetest"
)

// fakeAI answers by the stock named in the prompt ("MARKET" for the market prompt); a missing answer is an error.
type fakeAI struct {
	mutex   sync.Mutex
	answers map[string]string
	calls   map[string]int
}

func (ai *fakeAI) Generate(_ context.Context, prompt string, _ *genai.Schema) (string, provider.Usage, error) {
	key := "MARKET"
	if _, after, found := strings.Cut(prompt, "Stock: "); found {
		key, _, _ = strings.Cut(after, " ")
	}
	ai.mutex.Lock()
	defer ai.mutex.Unlock()
	ai.calls[key]++
	answer, found := ai.answers[key]
	if !found {
		return "", provider.Usage{}, errors.New("gemini: status 503 UNAVAILABLE")
	}
	return answer, provider.Usage{InputTokens: 3300, OutputTokens: 330}, nil
}

type fakeNews struct{}

func (fakeNews) CompanyNews(context.Context, string, time.Time, time.Time, int) ([]provider.News, error) {
	return sentNews(3), nil
}
func (fakeNews) GeneralNews(context.Context, int) ([]provider.News, error) { return sentNews(5), nil }

type fakeSignals map[string]stocks.DaySignal

func (days fakeSignals) DaySignal(_ context.Context, symbol string) (stocks.DaySignal, bool, error, error) {
	day, found := days[symbol]
	return day, found, nil, nil
}
func (days fakeSignals) DaySignals(_ context.Context, symbols []string) (map[string]stocks.DaySignal, error) {
	result := map[string]stocks.DaySignal{}
	for _, symbol := range symbols {
		if day, found := days[symbol]; found {
			result[symbol] = day
		}
	}
	return result, nil
}

func daySignal(asOfDate string, score int, label signals.Label, change float64) stocks.DaySignal {
	return stocks.DaySignal{ChangePercent: change, Signal: &signals.Signal{AsOfDate: asOfDate, Daily: signals.Rating{Score: score, Label: label}}}
}

const goodAnswer = `{"summary":"กราฟยังเป็นขาลง แต่มีข่าวดีที่ขัดกับกราฟ","points":["ราคาอยู่ใต้ EMA 50","RSI 38"],"importance":"HIGH","news":[{"id":1,"why":"ยอดขายอาจกลับมา","tone":"GOOD"}]}`

func TestService(t *testing.T) {
	ctx := context.Background()
	db := storetest.Pool(t)
	_, err := db.Exec(ctx, `
		INSERT INTO symbols (symbol, name, exchange, active) VALUES
		('NVDA', 'NVIDIA', 'NASDAQ', true), ('META', 'Meta', 'NASDAQ', true), ('KO', 'Coca-Cola', 'NYSE', true),
		('AMD', 'AMD', 'NASDAQ', true), ('NEW', 'New listing', 'NYSE', true), ('GONE', 'Gone', 'NYSE', false), ('OUT', 'Outside', 'NYSE', true);
		INSERT INTO watchlist_items (symbol, position) VALUES ('NVDA', 0), ('META', 1), ('AMD', 2), ('NEW', 3), ('GONE', 4);
		INSERT INTO daily_bars (symbol, date, open, high, low, close, volume) VALUES
		('NVDA', '2026-12-14', 1, 1, 1, 1, 1), ('NVDA', '2026-12-15', 1, 1, 1, 1, 1), ('NVDA', '2026-12-16', 1, 1, 1, 1, 1);
		INSERT INTO ai_insights (symbol, as_of_date, model, score, label, change_percent, importance, summary, points, news, input_tokens, output_tokens) VALUES
		('NVDA', '2026-12-12', 'old', -30, 'HOLD', 0.5, 'LOW', 'เก่า', '["p"]', '[]', 1, 1),
		('META', '2026-12-15', 'old', 80, 'ADD', 1.5, 'MEDIUM', 'วันนี้', '["p"]', '[]', 1, 1),
		('KO', '2026-12-12', 'old', -30, 'HOLD', 0.1, 'LOW', 'ของ KO', '["p"]', '[]', 1, 1)`)
	if err != nil {
		t.Fatal(err)
	}
	ai := &fakeAI{answers: map[string]string{"NVDA": goodAnswer, "OUT": goodAnswer, "MARKET": `{"items":[{"id":4,"why":"ดอกเบี้ย"}]}`}, calls: map[string]int{}}
	days := fakeSignals{
		"NVDA": daySignal("2026-12-15", -90, signals.LabelCaution, -1.8),
		"META": daySignal("2026-12-15", 80, signals.LabelAdd, 1.5),
		"AMD":  daySignal("2026-12-15", -30, signals.LabelHold, 3.2),
		"KO":   daySignal("2026-12-15", -30, signals.LabelHold, 0.1),
		"GONE": daySignal("2026-12-15", 0, signals.LabelHold, 0),
	}
	service := NewService(db, ai, fakeNews{}, days)
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC) // 05:00 New York: the 16th is not finished
	service.now = func() time.Time { return now }

	t.Run("unknown or inactive stock", func(t *testing.T) {
		for _, symbol := range []string{"ZZZZ", "GONE"} {
			if _, _, err := service.Stock(ctx, symbol); !errors.Is(err, stocks.ErrSymbolNotFound) {
				t.Errorf("%s: err = %v", symbol, err)
			}
		}
	})

	t.Run("no signal yet: null, no AI call", func(t *testing.T) {
		insight, problems, err := service.Stock(ctx, "NEW")
		if insight != nil || problems != nil || err != nil || ai.calls["NEW"] != 0 {
			t.Errorf("got %+v %v %v", insight, problems, err)
		}
	})

	t.Run("AI down: older insight marked stale", func(t *testing.T) {
		insight, problems, err := service.Stock(ctx, "KO")
		if err != nil || insight == nil || !insight.Stale || insight.AsOfDate != "2026-12-12" || len(problems) != 1 {
			t.Fatalf("got %+v %v %v", insight, problems, err)
		}
	})

	t.Run("AI down, nothing stored: null", func(t *testing.T) {
		days["AMD2"] = daySignal("2026-12-15", 0, signals.LabelHold, 0)
		if _, err := db.Exec(ctx, `INSERT INTO symbols (symbol, name, exchange) VALUES ('AMD2', 'x', 'NYSE')`); err != nil {
			t.Fatal(err)
		}
		insight, problems, err := service.Stock(ctx, "AMD2")
		if insight != nil || err != nil || len(problems) != 1 {
			t.Errorf("got %+v %v %v", insight, problems, err)
		}
	})

	t.Run("first view writes, the next view reads", func(t *testing.T) {
		insight, problems, err := service.Stock(ctx, "OUT")
		days["OUT"] = daySignal("2026-12-15", -90, signals.LabelCaution, -1.8)
		if insight != nil || err != nil || problems != nil {
			t.Fatalf("OUT had no signal before this line: %+v %v %v", insight, problems, err)
		}
		insight, problems, err = service.Stock(ctx, "OUT")
		if err != nil || problems != nil || insight == nil || insight.Stale || ai.calls["OUT"] != 1 {
			t.Fatalf("got %+v %v %v calls %d", insight, problems, err, ai.calls["OUT"])
		}
		if insight.Signal.Score != -90 || insight.Signal.Label != signals.LabelCaution || insight.Signal.PreviousLabel != nil ||
			insight.Importance != ImportanceHigh || len(insight.Points) != 2 || len(insight.News) != 1 ||
			insight.News[0].URL != "https://news/b" || insight.News[0].Stance != StanceAgainst || insight.ChangePercent != -1.8 {
			t.Errorf("insight = %+v", insight)
		}
		if _, _, _ = service.Stock(ctx, "OUT"); ai.calls["OUT"] != 1 {
			t.Error("a stored insight must not call the AI again")
		}
	})

	t.Run("job: writes missing, skips stored, logs failures", func(t *testing.T) {
		result, err := service.WriteWatchlist(ctx)
		if err != nil {
			t.Fatal(err)
		}
		// NVDA written, META stored, AMD fails (no answer), NEW has no signal, GONE inactive.
		if result.Written != 1 || result.Skipped != 1 || result.NoSignal != 1 || len(result.Failures) != 1 || !strings.Contains(result.Failures[0].Error(), "AMD") {
			t.Fatalf("result = %+v", result)
		}
		insight, _, _ := service.Stock(ctx, "NVDA")
		if insight == nil || insight.Signal.PreviousLabel == nil || *insight.Signal.PreviousLabel != signals.LabelHold {
			t.Errorf("previous label of NVDA = %+v", insight)
		}
		again, _ := service.WriteWatchlist(ctx)
		if again.Written != 0 || ai.calls["NVDA"] != 1 {
			t.Errorf("rerun wrote again: %+v", again)
		}
	})

	t.Run("ranked list", func(t *testing.T) {
		page, err := service.Ranked(ctx, 1, 10)
		if err != nil {
			t.Fatal(err)
		}
		// NVDA: HOLD → CAUTION and HIGH; META: no earlier insight, MEDIUM.
		if page.Total != 2 || len(page.Items) != 2 || page.Items[0].Symbol != "NVDA" || page.Items[1].Symbol != "META" || page.Items[0].Name != "NVIDIA" {
			t.Fatalf("page = %+v", page)
		}
		if page.Items[0].Stale || len(page.Items[0].Highlights) != 2 {
			t.Errorf("NVDA item = %+v", page.Items[0])
		}
		second, _ := service.Ranked(ctx, 2, 1)
		if second.TotalPages != 2 || len(second.Items) != 1 || second.Items[0].Symbol != "META" {
			t.Errorf("page 2 = %+v", second)
		}
	})

	t.Run("market: written once a day, stale when a newer day exists", func(t *testing.T) {
		if market, _ := service.Market(ctx); market != nil {
			t.Fatal("no market insight yet")
		}
		written, err := service.WriteMarket(ctx)
		if err != nil || !written {
			t.Fatalf("written %v err %v", written, err)
		}
		if written, _ := service.WriteMarket(ctx); written || ai.calls["MARKET"] != 1 {
			t.Error("second run must not call the AI")
		}
		market, err := service.Market(ctx)
		if err != nil || market.AsOfDate != "2026-12-15" || market.Stale || len(market.Items) != 1 || market.Items[0].URL != "https://news/e" {
			t.Fatalf("market = %+v err %v", market, err)
		}
		now = time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC) // the 16th is finished now
		if market, _ := service.Market(ctx); !market.Stale {
			t.Error("market insight of the 15th is stale on the 17th")
		}
	})

	t.Run("no API key: stored insights only", func(t *testing.T) {
		withoutKey := NewService(db, nil, fakeNews{}, days)
		withoutKey.now = service.now
		insight, problems, err := withoutKey.Stock(ctx, "KO")
		if err != nil || insight == nil || !insight.Stale || len(problems) != 1 || !errors.Is(problems[0], errNoAI) {
			t.Errorf("got %+v %v %v", insight, problems, err)
		}
	})
}
