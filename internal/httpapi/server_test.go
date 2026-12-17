package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"
)

type fakeDB struct{ err error }

func (fake fakeDB) Ping(context.Context) error { return fake.err }

func newTestServer(db Pinger, key string) http.Handler {
	return New(db, nil, nil, nil, nil, key, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler()
}

func get(handler http.Handler, path string, headers map[string]string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

// assertError checks the whole error body: status, code, requestId matching the
// header, a UTC timestamp, and no details key.
func assertError(t *testing.T, recorder *httptest.ResponseRecorder, wantStatus int, wantCode string) {
	t.Helper()
	if recorder.Code != wantStatus {
		t.Fatalf("status = %d, want %d", recorder.Code, wantStatus)
	}
	var body struct {
		Error map[string]any `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %s", recorder.Body)
	}
	if body.Error["code"] != wantCode || body.Error["message"] == "" {
		t.Fatalf("error = %v, want code %s and a message", body.Error, wantCode)
	}
	requestID := recorder.Header().Get("X-Request-Id")
	if requestID == "" || body.Error["requestId"] != requestID {
		t.Fatalf("requestId = %v, header = %q", body.Error["requestId"], requestID)
	}
	timestamp, _ := body.Error["timestamp"].(string)
	if parsed, err := time.Parse(time.RFC3339, timestamp); err != nil || !strings.HasSuffix(timestamp, "Z") || time.Since(parsed) > time.Minute {
		t.Fatalf("timestamp = %q, want recent UTC RFC 3339", timestamp)
	}
	if _, hasDetails := body.Error["details"]; hasDetails {
		t.Fatalf("details present on a non-parameter error: %v", body.Error)
	}
}

func TestHealthz(t *testing.T) {
	if recorder := get(newTestServer(fakeDB{}, ""), "/healthz", nil); recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"status":"ok"`) {
		t.Fatalf("db up: %d %s", recorder.Code, recorder.Body)
	}
	recorder := get(newTestServer(fakeDB{err: errors.New("connection refused")}, ""), "/healthz", nil)
	assertError(t, recorder, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE")
	if strings.Contains(recorder.Body.String(), "connection refused") {
		t.Fatal("database error leaked into the response")
	}
}

func TestAPIKey(t *testing.T) {
	handler := newTestServer(fakeDB{}, "secret")
	assertError(t, get(handler, "/api/v1/ping", nil), http.StatusUnauthorized, "AUTH_INVALID_API_KEY")
	assertError(t, get(handler, "/api/v1/ping", map[string]string{"X-API-Key": "wrong"}), http.StatusUnauthorized, "AUTH_INVALID_API_KEY")
	if recorder := get(handler, "/api/v1/ping", map[string]string{"X-API-Key": "secret"}); recorder.Code != http.StatusOK {
		t.Fatalf("with key: status = %d, want 200", recorder.Code)
	}
}

func TestRequestID(t *testing.T) {
	var logs bytes.Buffer
	handler := New(fakeDB{}, nil, nil, nil, nil, "", nil, slog.New(slog.NewJSONHandler(&logs, nil))).Handler()

	testCases := []struct {
		name     string
		incoming string
		wantSame bool
	}{
		{"generated when missing", "", false},
		{"caller's id reused", "fe-1234", true},
		{"too long replaced", strings.Repeat("a", 65), false},
		{"unsafe characters replaced", "bad id\n", false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			logs.Reset()
			headers := map[string]string{}
			if testCase.incoming != "" {
				headers["X-Request-Id"] = testCase.incoming
			}
			requestID := get(handler, "/healthz", headers).Header().Get("X-Request-Id")
			if testCase.wantSame {
				if requestID != testCase.incoming {
					t.Fatalf("X-Request-Id = %q, want %q", requestID, testCase.incoming)
				}
			} else if _, err := uuid.Parse(requestID); err != nil {
				t.Fatalf("X-Request-Id = %q, want a new UUID", requestID)
			}
			if !strings.Contains(logs.String(), `"requestId":"`+requestID+`"`) {
				t.Fatalf("log line lacks requestId %q: %s", requestID, logs.String())
			}
		})
	}
}

func TestUnknownRoutes(t *testing.T) {
	handler := newTestServer(fakeDB{}, "secret")
	assertError(t, get(handler, "/nothing-here", nil), http.StatusNotFound, "RESOURCE_NOT_FOUND")
	assertError(t, get(handler, "/api/v1/nothing-here", map[string]string{"X-API-Key": "secret"}), http.StatusNotFound, "RESOURCE_NOT_FOUND")
	// Real routes still win over the catch-alls.
	for _, path := range []string{"/healthz", "/swagger", "/openapi.yaml", "/api/v1/ping"} {
		if recorder := get(handler, path, map[string]string{"X-API-Key": "secret"}); recorder.Code != http.StatusOK || recorder.Body.Len() == 0 {
			t.Fatalf("%s: status = %d, body %d bytes", path, recorder.Code, recorder.Body.Len())
		}
	}
}

func TestDocsArePublic(t *testing.T) {
	handler := newTestServer(fakeDB{}, "secret")
	for _, path := range []string{"/swagger", "/openapi.yaml"} {
		if recorder := get(handler, path, nil); recorder.Code != http.StatusOK || recorder.Body.Len() == 0 {
			t.Fatalf("%s: status = %d, body %d bytes", path, recorder.Code, recorder.Body.Len())
		}
	}
}

func TestInvalidParams(t *testing.T) {
	recorder := httptest.NewRecorder()
	recorder.Header().Set("X-Request-Id", "fe-1234")
	InvalidParams(recorder, "invalid search parameters", []FieldError{
		{Field: "query", Reason: ReasonRequired},
		{Field: "pageSize", Reason: ReasonNotANumber},
	})
	want := `"details":[{"field":"query","reason":"REQUIRED"},{"field":"pageSize","reason":"NOT_A_NUMBER"}],"requestId":"fe-1234"`
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), `"code":"INVALID_PARAMETER"`) || !strings.Contains(recorder.Body.String(), want) {
		t.Fatalf("%d %s", recorder.Code, recorder.Body)
	}
}

func TestCORS(t *testing.T) {
	handler := New(fakeDB{}, nil, nil, nil, nil, "secret", []string{"http://localhost:3000"}, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler()
	preflight := func(origin string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodOptions, "/api/v1/watchlist", nil)
		request.Header.Set("Origin", origin)
		request.Header.Set("Access-Control-Request-Method", http.MethodPost)
		request.Header.Set("Access-Control-Request-Headers", "content-type, x-api-key")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}
	assertNoCORS := func(t *testing.T, recorder *httptest.ResponseRecorder) {
		t.Helper()
		for name := range recorder.Header() {
			if strings.HasPrefix(name, "Access-Control-") {
				t.Fatalf("unexpected %s header for a disallowed origin", name)
			}
		}
	}

	t.Run("preflight from allowed origin skips the key check", func(t *testing.T) {
		recorder := preflight("http://localhost:3000")
		if recorder.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204", recorder.Code)
		}
		want := map[string]string{
			"Access-Control-Allow-Origin":  "http://localhost:3000",
			"Access-Control-Allow-Methods": "GET, POST, PATCH, DELETE, OPTIONS",
			"Access-Control-Allow-Headers": "Content-Type, X-API-Key",
		}
		for name, value := range want {
			if got := recorder.Header().Get(name); got != value {
				t.Fatalf("%s = %q, want %q", name, got, value)
			}
		}
	})

	t.Run("preflight from other origin gets no CORS headers", func(t *testing.T) {
		recorder := preflight("http://evil.example")
		if recorder.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204", recorder.Code)
		}
		assertNoCORS(t, recorder)
	})

	t.Run("request from allowed origin exposes X-Request-Id, also on 401", func(t *testing.T) {
		for key, wantStatus := range map[string]int{"secret": http.StatusOK, "wrong": http.StatusUnauthorized} {
			recorder := get(handler, "/api/v1/ping", map[string]string{"Origin": "http://localhost:3000", "X-API-Key": key})
			if recorder.Code != wantStatus {
				t.Fatalf("key %q: status = %d, want %d", key, recorder.Code, wantStatus)
			}
			if recorder.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" || recorder.Header().Get("Access-Control-Expose-Headers") != "X-Request-Id" {
				t.Fatalf("key %q: CORS headers = %v", key, recorder.Header())
			}
		}
	})

	t.Run("request from other origin gets no CORS headers", func(t *testing.T) {
		recorder := get(handler, "/api/v1/ping", map[string]string{"Origin": "http://evil.example", "X-API-Key": "secret"})
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", recorder.Code)
		}
		assertNoCORS(t, recorder)
	})
}
