// Package insight writes, stores and serves the AI insight of a stock and of the market (B13):
// Gemini explains the chart signal and the recent Finnhub news in Thai. Facts (score, label,
// headlines, links, times) always come from our data; the AI only picks and explains.
package insight

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	"google.golang.org/genai"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/signals"
)

type Importance string

const (
	ImportanceHigh   Importance = "HIGH"
	ImportanceMedium Importance = "MEDIUM"
	ImportanceLow    Importance = "LOW"
)

// Stance says whether a news item points the same way as the chart signal.
type Stance string

const (
	StanceSupports Stance = "SUPPORTS"
	StanceAgainst  Stance = "AGAINST"
	StanceNeutral  Stance = "NEUTRAL"
)

// Tone is the AI's read of one news item for the company; the code turns it into a Stance.
type Tone string

const (
	ToneGood  Tone = "GOOD"
	ToneBad   Tone = "BAD"
	ToneMixed Tone = "MIXED"
)

// stanceOf compares a news item's tone with the chart label: news pointing the way of the chart
// supports it. Done in code because the model got this comparison wrong on 2 of 9 stocks (17 Dec 2026).
func stanceOf(tone Tone, label signals.Label) Stance {
	switch {
	case tone == ToneMixed || label == signals.LabelHold:
		return StanceNeutral
	case (tone == ToneGood) == (label == signals.LabelAdd):
		return StanceSupports
	default:
		return StanceAgainst
	}
}

// Highlight names a ranking rule an Overview item matched.
type Highlight string

const (
	HighlightLabelChanged   Highlight = "LABEL_CHANGED"
	HighlightHighImportance Highlight = "HIGH_IMPORTANCE"
	HighlightBigMove        Highlight = "BIG_MOVE"
)

// The values openapi.yaml must list as enums (a test keeps them equal).
var (
	Importances = []Importance{ImportanceHigh, ImportanceMedium, ImportanceLow}
	Stances     = []Stance{StanceSupports, StanceAgainst, StanceNeutral}
	Highlights  = []Highlight{HighlightLabelChanged, HighlightHighImportance, HighlightBigMove}
)

const (
	maxNewsSent       = 30 // company news items in one prompt
	maxMarketNewsSent = 40
	maxNewsPicked     = 5
	maxPoints         = 3
	bigMovePercent    = 3.0
)

// Signal is the chart signal an insight was written from.
type Signal struct {
	Score         int            `json:"score"`
	Label         signals.Label  `json:"label"`
	PreviousLabel *signals.Label `json:"previousLabel"` // label of the stock's insight before, null if none
}

type NewsItem struct {
	Headline    string    `json:"headline"`
	Source      string    `json:"source"`
	URL         string    `json:"url"`
	PublishedAt time.Time `json:"publishedAt"`
	Why         string    `json:"why"`
	Stance      Stance    `json:"stance"`
}

// Stock is the answer of GET /api/v1/stocks/{symbol}/insight.
type Stock struct {
	Symbol        string     `json:"symbol"`
	AsOfDate      string     `json:"asOfDate"`
	CreatedAt     time.Time  `json:"createdAt"`
	Stale         bool       `json:"stale"`
	Signal        Signal     `json:"signal"`
	ChangePercent float64    `json:"changePercent"`
	Importance    Importance `json:"importance"`
	Summary       string     `json:"summary"`
	Points        []string   `json:"points"`
	News          []NewsItem `json:"news"`
}

// Ranked is one item of GET /api/v1/insights.
type Ranked struct {
	Symbol        string      `json:"symbol"`
	Name          string      `json:"name"`
	AsOfDate      string      `json:"asOfDate"`
	CreatedAt     time.Time   `json:"createdAt"`
	Stale         bool        `json:"stale"`
	Signal        Signal      `json:"signal"`
	ChangePercent float64     `json:"changePercent"`
	Importance    Importance  `json:"importance"`
	Highlights    []Highlight `json:"highlights"`
	Summary       string      `json:"summary"`
	position      int         // watchlist order, breaks ties
}

type Page struct {
	Items      []Ranked `json:"items"`
	Page       int      `json:"page"`
	PageSize   int      `json:"pageSize"`
	Total      int      `json:"total"`
	TotalPages int      `json:"totalPages"`
}

type MarketItem struct {
	Headline    string    `json:"headline"`
	Source      string    `json:"source"`
	URL         string    `json:"url"`
	PublishedAt time.Time `json:"publishedAt"`
	Why         string    `json:"why"`
}

// Market is the answer of GET /api/v1/market/insight.
type Market struct {
	AsOfDate  string       `json:"asOfDate"`
	CreatedAt time.Time    `json:"createdAt"`
	Stale     bool         `json:"stale"`
	Items     []MarketItem `json:"items"`
}

const stockRules = `You write a short daily note in Thai for a beginner investor about one US stock.
Rules:
- Use only the data below. Do not invent numbers, events or prices. Never tell the reader to buy, sell or hold, and give no price targets.
- Labels: ADD = the chart is strong (uptrend), HOLD = mixed, CAUTION = the chart is weak (downtrend). The label comes from fixed chart rules, not from you.
- summary: 130-150 Thai characters. The single most important thing today. If important news goes against the chart, say so. Do not list every number.
- points: 2-3 short points about the chart, each at most 100 characters.
- news: at most 5 items, most important first, picked by id from the news list. Only news mainly about this company. Skip gossip, personal life, generic stock lists and items that only mention the company in passing. Empty list if none qualifies.
  - why: one Thai sentence on why it matters.
  - tone for the company's business or share price: GOOD, BAD, or MIXED when unclear or both.
- importance: how much today's news could move this stock.
  - HIGH only for news about this company itself from the last 2 days that can move the price a lot: earnings or guidance, a lawsuit, investigation or regulation aimed at the company, export rules hitting its products, a merger or acquisition, a CEO change. Most days are not HIGH.
  - MEDIUM for other news mainly about the company (products, deals, analyst views).
  - LOW when no news mainly about the company qualifies.
  - Stock-list articles, opinion pieces and moves of the whole market are never HIGH.`

const marketRules = `You pick today's market-wide news for a beginner investor in US stocks and explain each in Thai.
Rules:
- Use only the news below. Never tell the reader to buy or sell.
- items: at most 5, most important first, picked by id. Only news that moves the whole US market (rates, inflation, jobs, central banks, trade and tariffs, war and oil, broad index moves). Skip single-company news and unrelated world news.
- why: one Thai sentence on what it means for US stocks.`

func stringSchema(values ...string) *genai.Schema {
	return &genai.Schema{Type: genai.TypeString, Enum: values}
}

var (
	stockSchema = &genai.Schema{Type: genai.TypeObject, Required: []string{"summary", "points", "importance", "news"},
		Properties: map[string]*genai.Schema{
			"summary":    {Type: genai.TypeString},
			"points":     {Type: genai.TypeArray, Items: &genai.Schema{Type: genai.TypeString}},
			"importance": stringSchema(string(ImportanceHigh), string(ImportanceMedium), string(ImportanceLow)),
			"news": {Type: genai.TypeArray, Items: &genai.Schema{Type: genai.TypeObject, Required: []string{"id", "why", "tone"},
				Properties: map[string]*genai.Schema{
					"id":   {Type: genai.TypeInteger},
					"why":  {Type: genai.TypeString},
					"tone": stringSchema(string(ToneGood), string(ToneBad), string(ToneMixed)),
				}}},
		}}
	marketSchema = &genai.Schema{Type: genai.TypeObject, Required: []string{"items"},
		Properties: map[string]*genai.Schema{
			"items": {Type: genai.TypeArray, Items: &genai.Schema{Type: genai.TypeObject, Required: []string{"id", "why"},
				Properties: map[string]*genai.Schema{"id": {Type: genai.TypeInteger}, "why": {Type: genai.TypeString}}}},
		}}
)

// stockPrompt is the rules, the chart data and the news, each news item with its index as id.
func stockPrompt(symbol, name string, signal *signals.Signal, changePercent float64, news []provider.News) string {
	var text strings.Builder
	fmt.Fprintf(&text, "%s\n\nChart data:\nStock: %s (%s)\nTrading day: %s, change that day %.2f%%\n", stockRules, symbol, name, signal.AsOfDate, changePercent)
	fmt.Fprintf(&text, "Daily chart signal: score %d (range -100..100), label %s; reasons: %s\n", signal.Daily.Score, signal.Daily.Label, reasons(signal.Daily))
	if signal.Monthly != nil {
		fmt.Fprintf(&text, "Monthly chart signal (weekly bars): score %d, label %s; reasons: %s\n", signal.Monthly.Score, signal.Monthly.Label, reasons(*signal.Monthly))
	} else {
		text.WriteString("Monthly chart signal: not enough history\n")
	}
	fmt.Fprintf(&text, "Risk: stop-loss (close - 2xATR) %.2f, ATR %.2f\n\nNews (id, time, source, headline, summary):\n", signal.Risk.StopLoss, signal.Risk.ATR)
	writeNews(&text, news)
	return text.String()
}

func marketPrompt(news []provider.News) string {
	var text strings.Builder
	text.WriteString(marketRules + "\n\nNews (id, time, source, headline, summary):\n")
	writeNews(&text, news)
	return text.String()
}

func reasons(rating signals.Rating) string {
	parts := make([]string, 0, len(rating.Reasons))
	for _, reason := range rating.Reasons {
		part := string(reason.Code)
		if reason.Value != nil {
			part += fmt.Sprintf("=%g", *reason.Value)
		}
		parts = append(parts, fmt.Sprintf("%s (%+d)", part, reason.Points))
	}
	return strings.Join(parts, ", ")
}

func writeNews(text *strings.Builder, news []provider.News) {
	for index, item := range news {
		summary := []rune(item.Summary)
		fmt.Fprintf(text, "[%d] %s UTC | %s | %s | %s\n", index, time.Unix(item.Time, 0).UTC().Format("2006-01-02 15:04"),
			item.Source, item.Headline, string(summary[:min(len(summary), 300)]))
	}
}

// stockAnswer is what the AI sends back for a stock; checkStock turns it into stored fields.
type stockAnswer struct {
	Summary    string     `json:"summary"`
	Points     []string   `json:"points"`
	Importance Importance `json:"importance"`
	News       []struct {
		ID   int    `json:"id"`
		Why  string `json:"why"`
		Tone Tone   `json:"tone"`
	} `json:"news"`
}

var errBadAnswer = errors.New("AI answer does not follow the rules")

// checkStock parses the AI answer. Missing summary or points, a value outside the enums, or text in a
// script other than Thai or Latin is an error; news ids not in the list sent are dropped, the news
// fields come from that list, and each stance is the item's tone against label.
func checkStock(text string, sent []provider.News, label signals.Label) (summary string, points []string, importance Importance, news []NewsItem, err error) {
	var answer stockAnswer
	if err := json.Unmarshal([]byte(text), &answer); err != nil {
		return "", nil, "", nil, fmt.Errorf("%w: %v", errBadAnswer, err)
	}
	summary = strings.TrimSpace(answer.Summary)
	for _, point := range answer.Points {
		if point = strings.TrimSpace(point); point != "" && len(points) < maxPoints {
			points = append(points, point)
		}
	}
	if summary == "" || len(points) == 0 || !slices.Contains(Importances, answer.Importance) {
		return "", nil, "", nil, fmt.Errorf("%w: summary, points or importance", errBadAnswer)
	}
	if !readable(summary) || !readable(points...) {
		return "", nil, "", nil, fmt.Errorf("%w: letters outside Thai and Latin", errBadAnswer)
	}
	news = []NewsItem{}
	picked := map[int]bool{}
	for _, item := range answer.News {
		if !slices.Contains([]Tone{ToneGood, ToneBad, ToneMixed}, item.Tone) || !readable(item.Why) {
			return "", nil, "", nil, fmt.Errorf("%w: news tone %q or why", errBadAnswer, item.Tone)
		}
		if item.ID < 0 || item.ID >= len(sent) || picked[item.ID] || len(news) == maxNewsPicked {
			continue
		}
		picked[item.ID] = true
		source := sent[item.ID]
		news = append(news, NewsItem{Headline: source.Headline, Source: source.Source, URL: source.URL,
			PublishedAt: time.Unix(source.Time, 0).UTC(), Why: strings.TrimSpace(item.Why), Stance: stanceOf(item.Tone, label)})
	}
	return summary, points, answer.Importance, news, nil
}

// readable is false when a text has letters of another script: the model sometimes slips a few
// Arabic letters into Thai (seen 17 Dec 2026).
func readable(texts ...string) bool {
	for _, text := range texts {
		for _, letter := range text {
			if unicode.IsLetter(letter) && !unicode.In(letter, unicode.Thai, unicode.Latin) {
				return false
			}
		}
	}
	return true
}

func checkMarket(text string, sent []provider.News) ([]MarketItem, error) {
	var answer struct {
		Items []struct {
			ID  int    `json:"id"`
			Why string `json:"why"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(text), &answer); err != nil {
		return nil, fmt.Errorf("%w: %v", errBadAnswer, err)
	}
	for _, item := range answer.Items {
		if !readable(item.Why) {
			return nil, fmt.Errorf("%w: letters outside Thai and Latin", errBadAnswer)
		}
	}
	items := []MarketItem{}
	picked := map[int]bool{}
	for _, item := range answer.Items {
		if item.ID < 0 || item.ID >= len(sent) || picked[item.ID] || len(items) == maxNewsPicked {
			continue
		}
		picked[item.ID] = true
		source := sent[item.ID]
		items = append(items, MarketItem{Headline: source.Headline, Source: source.Source, URL: source.URL,
			PublishedAt: time.Unix(source.Time, 0).UTC(), Why: strings.TrimSpace(item.Why)})
	}
	return items, nil
}

// rank orders Overview items: label changed, then HIGH importance, then a move of 3 % or more, then
// the size of the score; ties keep watchlist order. It fills Highlights with the rules each item matched.
func rank(items []Ranked) {
	for index := range items {
		item := &items[index]
		item.Highlights = []Highlight{}
		if item.Signal.PreviousLabel != nil && *item.Signal.PreviousLabel != item.Signal.Label {
			item.Highlights = append(item.Highlights, HighlightLabelChanged)
		}
		if item.Importance == ImportanceHigh {
			item.Highlights = append(item.Highlights, HighlightHighImportance)
		}
		if math.Abs(item.ChangePercent) >= bigMovePercent {
			item.Highlights = append(item.Highlights, HighlightBigMove)
		}
	}
	slices.SortStableFunc(items, func(first, second Ranked) int {
		for _, highlight := range Highlights {
			if order := cmp.Compare(b2i(slices.Contains(second.Highlights, highlight)), b2i(slices.Contains(first.Highlights, highlight))); order != 0 {
				return order
			}
		}
		if order := cmp.Compare(abs(second.Signal.Score), abs(first.Signal.Score)); order != 0 {
			return order
		}
		return cmp.Compare(first.position, second.position)
	})
}

func b2i(value bool) int {
	if value {
		return 1
	}
	return 0
}

func abs(value int) int { return max(value, -value) }
