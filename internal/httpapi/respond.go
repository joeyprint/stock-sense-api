package httpapi

import (
	"encoding/json"
	"net/http"
	"time"
)

// JSON keys are camelCase. Data from Alpaca or Finnhub carries its own
// source: { provider, asOfTime, delayed } inside data.
type envelope struct {
	Data any `json:"data"`
}

// Error codes are UPPER_SNAKE_CASE and stable: clients branch on them.
const (
	CodeInvalidParameter   = "INVALID_PARAMETER"
	CodeInvalidAPIKey      = "AUTH_INVALID_API_KEY"
	CodeResourceNotFound   = "RESOURCE_NOT_FOUND"
	CodeInternalError      = "INTERNAL_ERROR"
	CodeServiceUnavailable = "SERVICE_UNAVAILABLE"
	CodeWatchlistFull      = "WATCHLIST_FULL"
)

// Reasons for a FieldError.
const (
	ReasonRequired      = "REQUIRED"
	ReasonTooLong       = "TOO_LONG"
	ReasonNotANumber    = "NOT_A_NUMBER"
	ReasonOutOfRange    = "OUT_OF_RANGE"
	ReasonInvalidFormat = "INVALID_FORMAT"
	ReasonMismatch      = "MISMATCH"
)

// FieldError names one bad request parameter, as the client sent it.
type FieldError struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

type apiError struct {
	Code      string       `json:"code"`
	Message   string       `json:"message"`
	Details   []FieldError `json:"details,omitempty"`
	RequestID string       `json:"requestId"`
	Timestamp string       `json:"timestamp"`
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// OK writes { data }.
func OK(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusOK, envelope{Data: data})
}

// Error writes { error: { code, message, requestId, timestamp } }. The message is
// shown to clients: never put SQL, stack traces or provider bodies in it.
func Error(w http.ResponseWriter, status int, code, message string) {
	writeError(w, status, apiError{Code: code, Message: message})
}

// InvalidParams writes 400 INVALID_PARAMETER listing every bad field.
func InvalidParams(w http.ResponseWriter, message string, details []FieldError) {
	writeError(w, http.StatusBadRequest, apiError{Code: CodeInvalidParameter, Message: message, Details: details})
}

func writeError(w http.ResponseWriter, status int, body apiError) {
	// withRequestID set the header before any handler ran.
	body.RequestID = w.Header().Get(requestIDHeader)
	body.Timestamp = time.Now().UTC().Format(time.RFC3339)
	writeJSON(w, status, map[string]apiError{"error": body})
}
