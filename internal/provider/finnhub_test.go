package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFinnhubCompanyProfile(t *testing.T) {
	nvidia := `{"ticker":"NVDA","name":"NVIDIA Corporation","finnhubIndustry":"Semiconductors","logo":"https://static2.finnhub.io/nvda.png","weburl":"https://www.nvidia.com","ipo":"1999-01-22","marketCapitalization":3129625.88}`
	testCases := []struct {
		name      string
		status    int
		body      string
		wantFound bool
		wantErr   string
	}{
		{"full profile", 200, nvidia, true, ""},
		{"empty object for an ETF", 200, `{}`, false, ""},
		{"rate limited", 429, `{"error":"API limit reached"}`, false, "status 429: {\"error\":\"API limit reached\"}"},
		{"invalid json", 200, `{"name":`, false, "decode"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			fakeFinnhub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/stock/profile2" || r.URL.Query().Get("symbol") != "BRK.B" {
					t.Errorf("unexpected request %s", r.URL)
				}
				if r.Header.Get("X-Finnhub-Token") != "token" || r.URL.Query().Has("token") {
					t.Errorf("token must be sent as a header only")
				}
				w.WriteHeader(testCase.status)
				_, _ = w.Write([]byte(testCase.body))
			}))
			defer fakeFinnhub.Close()

			profile, found, err := NewFinnhub(fakeFinnhub.URL, "token").CompanyProfile(context.Background(), "BRK.B")
			if testCase.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), testCase.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, testCase.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if found != testCase.wantFound {
				t.Fatalf("found = %v, want %v", found, testCase.wantFound)
			}
			want := CompanyProfile{}
			if found {
				want = CompanyProfile{Name: "NVIDIA Corporation", Industry: "Semiconductors", LogoURL: "https://static2.finnhub.io/nvda.png", Website: "https://www.nvidia.com", IPODate: "1999-01-22", MarketCapMillionsUSD: 3129625.88}
			}
			if profile != want {
				t.Fatalf("profile = %+v", profile)
			}
		})
	}
}
