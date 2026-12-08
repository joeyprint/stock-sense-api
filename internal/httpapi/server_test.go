package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func newTestServer(db Pinger, key string) http.Handler {
	return New(db, key, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler()
}

func TestHealthz(t *testing.T) {
	cases := []struct {
		name string
		db   fakeDB
		want int
	}{
		{"db up", fakeDB{}, http.StatusOK},
		{"db down", fakeDB{err: errors.New("down")}, http.StatusServiceUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			newTestServer(c.db, "").ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/healthz", nil))
			if rr.Code != c.want {
				t.Fatalf("status = %d, want %d", rr.Code, c.want)
			}
		})
	}
}

func TestAPIKey(t *testing.T) {
	h := newTestServer(fakeDB{}, "secret")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil))
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("no key: status = %d, want 401", rr.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
	req.Header.Set("X-API-Key", "secret")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("with key: status = %d, want 200", rr.Code)
	}
}

func TestDocsArePublic(t *testing.T) {
	h := newTestServer(fakeDB{}, "secret")
	for _, path := range []string{"/docs", "/openapi.yaml"} {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
		if rr.Code != http.StatusOK || rr.Body.Len() == 0 {
			t.Fatalf("%s: status = %d, body %d bytes", path, rr.Code, rr.Body.Len())
		}
	}
}
