package insight

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/signals"
)

func sentNews(count int) []provider.News {
	news := make([]provider.News, count)
	for index := range news {
		news[index] = provider.News{Headline: "headline " + string(rune('A'+index)), Source: "Yahoo",
			URL: "https://news/" + string(rune('a'+index)), Summary: "summary", Time: 1797400000 + int64(index)}
	}
	return news
}

func TestCheckStock(t *testing.T) {
	sent := sentNews(3)
	testCases := []struct {
		name      string
		answer    string
		wantErr   bool
		wantNews  []string // headlines
		wantPoint int
	}{
		{"good answer", `{"summary":" สรุป ","points":["a","b"],"importance":"HIGH","news":[{"id":2,"why":"w","tone":"GOOD"},{"id":0,"why":"w","tone":"BAD"}]}`, false, []string{"headline C", "headline A"}, 2},
		{"id not sent and repeated id dropped", `{"summary":"s","points":["a"],"importance":"LOW","news":[{"id":41,"why":"w","tone":"MIXED"},{"id":1,"why":"w","tone":"MIXED"},{"id":1,"why":"w","tone":"MIXED"},{"id":-1,"why":"w","tone":"MIXED"}]}`, false, []string{"headline B"}, 1},
		{"more than 3 points cut", `{"summary":"s","points":["a","b","c","d"," "],"importance":"MEDIUM","news":[]}`, false, []string{}, 3},
		{"empty object", `{}`, true, nil, 0},
		{"empty summary", `{"summary":"  ","points":["a"],"importance":"LOW","news":[]}`, true, nil, 0},
		{"no points", `{"summary":"s","points":[],"importance":"LOW","news":[]}`, true, nil, 0},
		{"importance outside the enum", `{"summary":"s","points":["a"],"importance":"URGENT","news":[]}`, true, nil, 0},
		{"tone outside the enum", `{"summary":"s","points":["a"],"importance":"LOW","news":[{"id":0,"why":"w","tone":"BULLISH"}]}`, true, nil, 0},
		{"Arabic letters in the summary", `{"summary":"META เالفหุ้นขยับ","points":["a"],"importance":"LOW","news":[]}`, true, nil, 0},
		{"Arabic letters in a why", `{"summary":"s","points":["a"],"importance":"LOW","news":[{"id":0,"why":"ข่าวال","tone":"GOOD"}]}`, true, nil, 0},
		{"not JSON", `สรุป`, true, nil, 0},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			summary, points, _, news, err := checkStock(testCase.answer, sent, signals.LabelCaution)
			if testCase.wantErr {
				if !errors.Is(err, errBadAnswer) {
					t.Fatalf("err = %v, want errBadAnswer", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			headlines := []string{}
			for _, item := range news {
				headlines = append(headlines, item.Headline)
			}
			if strings.TrimSpace(summary) != summary || len(points) != testCase.wantPoint || !reflect.DeepEqual(headlines, testCase.wantNews) {
				t.Errorf("summary %q points %v news %v", summary, points, headlines)
			}
		})
	}
	_, _, _, news, _ := checkStock(`{"summary":"s","points":["a"],"importance":"LOW","news":[{"id":1,"why":" w ","tone":"GOOD"}]}`, sent, signals.LabelCaution)
	want := NewsItem{Headline: "headline B", Source: "Yahoo", URL: "https://news/b", PublishedAt: time.Unix(1797400001, 0).UTC(), Why: "w", Stance: StanceAgainst}
	if news[0] != want {
		t.Errorf("news item = %+v, want facts from Finnhub", news[0])
	}
}

func TestCheckMarketKeepsFiveKnownItems(t *testing.T) {
	answer := `{"items":[{"id":0,"why":"a"},{"id":9,"why":"x"},{"id":1,"why":"b"},{"id":2,"why":"c"},{"id":3,"why":"d"},{"id":4,"why":"e"},{"id":5,"why":"f"}]}`
	items, err := checkMarket(answer, sentNews(8))
	if err != nil || len(items) != 5 || items[0].URL != "https://news/a" || items[4].Why != "e" {
		t.Fatalf("items %+v err %v", items, err)
	}
	if _, err := checkMarket(`[`, sentNews(1)); !errors.Is(err, errBadAnswer) {
		t.Errorf("err = %v", err)
	}
}

func TestRank(t *testing.T) {
	hold, add := signals.LabelHold, signals.LabelAdd
	item := func(symbol string, label signals.Label, previous *signals.Label, importance Importance, change float64, score, position int) Ranked {
		return Ranked{Symbol: symbol, Signal: Signal{Score: score, Label: label, PreviousLabel: previous}, Importance: importance, ChangePercent: change, position: position}
	}
	items := []Ranked{
		item("TIE_B", signals.LabelHold, &hold, ImportanceLow, 0, 20, 7),
		item("TIE_A", signals.LabelHold, &hold, ImportanceLow, 0, -20, 6),
		item("BIG_SCORE", signals.LabelCaution, nil, ImportanceLow, 1, -90, 5),
		item("MOVE", signals.LabelHold, nil, ImportanceMedium, -3, 10, 4),
		item("HIGH", signals.LabelAdd, &add, ImportanceHigh, 0.5, 80, 3),
		item("CHANGED", signals.LabelCaution, &hold, ImportanceMedium, 1, -60, 2),
		item("CHANGED_HIGH_MOVE", signals.LabelCaution, &hold, ImportanceHigh, 4, -40, 1),
	}
	rank(items)
	var order []string
	for _, ranked := range items {
		order = append(order, ranked.Symbol)
	}
	if want := []string{"CHANGED_HIGH_MOVE", "CHANGED", "HIGH", "MOVE", "BIG_SCORE", "TIE_A", "TIE_B"}; !reflect.DeepEqual(order, want) {
		t.Errorf("order = %v, want %v", order, want)
	}
	if want := []Highlight{HighlightLabelChanged, HighlightHighImportance, HighlightBigMove}; !reflect.DeepEqual(items[0].Highlights, want) {
		t.Errorf("highlights = %v", items[0].Highlights)
	}
	if items[4].Highlights == nil || len(items[4].Highlights) != 0 {
		t.Errorf("no rule matched should give an empty list, got %v", items[4].Highlights)
	}
}

func TestStockPrompt(t *testing.T) {
	value := 38.2
	signal := &signals.Signal{AsOfDate: "2026-12-15",
		Daily: signals.Rating{Score: -90, Label: signals.LabelCaution, Reasons: []signals.Reason{
			{Code: signals.CodeSupertrendDown, Points: -25}, {Code: signals.CodeRSIWeak, Value: &value, Points: -10}}},
		Risk: signals.Risk{StopLoss: 110.5, ATR: 5.36}}
	news := sentNews(2)
	news[1].Summary = strings.Repeat("ข", 400)
	prompt := stockPrompt("NVDA", "NVIDIA", signal, -1.8, news)
	for _, want := range []string{"NVDA (NVIDIA)", "2026-12-15, change that day -1.80%", "score -90", "label CAUTION",
		string(signals.CodeSupertrendDown) + " (-25)", string(signals.CodeRSIWeak) + "=38.2 (-10)", "Monthly chart signal: not enough history",
		"stop-loss (close - 2xATR) 110.50", "[0] ", "| Yahoo | headline A |", "[1] ", "Most days are not HIGH"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt is missing %q", want)
		}
	}
	if strings.Contains(prompt, strings.Repeat("ข", 301)) {
		t.Error("news summaries are cut at 300 characters")
	}
}

func TestStanceOf(t *testing.T) {
	for _, testCase := range []struct {
		tone  Tone
		label signals.Label
		want  Stance
	}{
		{ToneGood, signals.LabelAdd, StanceSupports},
		{ToneBad, signals.LabelCaution, StanceSupports},
		{ToneGood, signals.LabelCaution, StanceAgainst}, // TSLA robotaxi news on a falling chart
		{ToneBad, signals.LabelAdd, StanceAgainst},
		{ToneGood, signals.LabelHold, StanceNeutral}, // KO: a HOLD chart has no direction
		{ToneMixed, signals.LabelAdd, StanceNeutral},
	} {
		if got := stanceOf(testCase.tone, testCase.label); got != testCase.want {
			t.Errorf("%s news, %s chart: got %s, want %s", testCase.tone, testCase.label, got, testCase.want)
		}
	}
}
