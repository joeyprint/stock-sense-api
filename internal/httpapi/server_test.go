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

func (fake fakeDB) Ping(context.Context) error { return fake.err }

func newTestServer(db Pinger, key string) http.Handler {
	return New(db, key, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler()
}

func TestHealthz(t *testing.T) {
	testCases := []struct {
		name string
		db   fakeDB
		want int
	}{
		{"db up", fakeDB{}, http.StatusOK},
		{"db down", fakeDB{err: errors.New("down")}, http.StatusServiceUnavailable},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			newTestServer(testCase.db, "").ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))
			if recorder.Code != testCase.want {
				t.Fatalf("status = %d, want %d", recorder.Code, testCase.want)
			}
		})
	}
}

func TestAPIKey(t *testing.T) {
	handler := newTestServer(fakeDB{}, "secret")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("no key: status = %d, want 401", recorder.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
	req.Header.Set("X-API-Key", "secret")
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("with key: status = %d, want 200", recorder.Code)
	}
}

func TestDocsArePublic(t *testing.T) {
	handler := newTestServer(fakeDB{}, "secret")
	for _, path := range []string{"/docs", "/openapi.yaml"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusOK || recorder.Body.Len() == 0 {
			t.Fatalf("%s: status = %d, body %d bytes", path, recorder.Code, recorder.Body.Len())
		}
	}
}
