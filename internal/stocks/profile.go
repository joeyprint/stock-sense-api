// Package stocks gathers what the stock details page shows from the database and the providers.
package stocks

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/store/queries"
)

const profileMaxAge = 7 * 24 * time.Hour

// ProfileSource is the Finnhub call LoadProfile needs; tests pass a fake.
type ProfileSource interface {
	CompanyProfile(ctx context.Context, symbol string) (provider.CompanyProfile, bool, error)
}

// LoadProfile returns the symbol's stored profile, first asking Finnhub when none is stored
// or it is 7 days old, and setting the symbol's type from the answer. A stored row with
// ProfileFound false means Finnhub had nothing. When Finnhub fails, LoadProfile returns
// what is stored (nil if nothing) and the failure as providerErr; err is a database failure.
func LoadProfile(ctx context.Context, db queries.DBTX, source ProfileSource, symbol, symbolName string, now time.Time) (profile *queries.CompanyProfile, providerErr, err error) {
	store := queries.New(db)
	stored, err := storedProfile(ctx, store, symbol)
	if err != nil || (stored != nil && now.Sub(stored.FetchedAt.Time) < profileMaxAge) {
		return stored, nil, err
	}
	fetched, found, providerErr := source.CompanyProfile(ctx, symbol)
	if providerErr != nil {
		return stored, providerErr, nil
	}
	err = store.SaveCompanyProfile(ctx, queries.SaveCompanyProfileParams{
		Symbol:       symbol,
		SymbolType:   symbolType(found, symbolName),
		Name:         optionalText(fetched.Name),
		Industry:     optionalText(fetched.Industry),
		LogoUrl:      optionalText(fetched.LogoURL),
		Website:      optionalText(fetched.Website),
		IpoDate:      optionalDate(fetched.IPODate),
		MarketCap:    wholeDollars(fetched.MarketCapMillionsUSD),
		ProfileFound: found,
		FetchedAt:    pgtype.Timestamptz{Time: now, Valid: true},
	})
	if err != nil {
		return nil, nil, err
	}
	saved, err := storedProfile(ctx, store, symbol)
	return saved, nil, err
}

func storedProfile(ctx context.Context, store *queries.Queries, symbol string) (*queries.CompanyProfile, error) {
	profile, err := store.GetCompanyProfile(ctx, symbol)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &profile, nil
}

var (
	etfWord = regexp.MustCompile(`(?i)\b(ETF|ETN|Fund|Trust)\b`)
	// Issuers whose ETF names may lack the word ETF, e.g. "ProShares UltraPro QQQ" (TQQQ).
	etfIssuers = []string{"ProShares", "Direxion", "iShares", "SPDR", "Invesco", "Vanguard", "GraniteShares",
		"Leverage Shares", "YieldMax", "Roundhill", "Tradr", "Defiance", "T-Rex"}
)

// symbolType: Finnhub's free plan has profiles for stocks but not ETFs, so a missing
// profile plus an ETF-like name means etf. Closed-end funds ("… Fund") also land in etf.
func symbolType(profileFound bool, name string) string {
	if profileFound {
		return "stock"
	}
	if etfWord.MatchString(name) {
		return "etf"
	}
	for _, issuer := range etfIssuers {
		if len(name) >= len(issuer) && strings.EqualFold(name[:len(issuer)], issuer) {
			return "etf"
		}
	}
	return "unknown"
}

func optionalText(value string) pgtype.Text {
	return pgtype.Text{String: value, Valid: value != ""}
}

func optionalDate(value string) pgtype.Date {
	date, err := time.Parse(time.DateOnly, value)
	return pgtype.Date{Time: date, Valid: err == nil}
}

func wholeDollars(millions float64) pgtype.Int8 {
	return pgtype.Int8{Int64: int64(math.Round(millions * 1e6)), Valid: millions > 0}
}
