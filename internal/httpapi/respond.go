package httpapi

import (
	"encoding/json"
	"net/http"
	"time"
)

// Meta says where data came from and how fresh it is, so the UI can show it.
type Meta struct {
	Source  string    `json:"source,omitempty"`
	AsOf    time.Time `json:"as_of"`
	Delayed bool      `json:"delayed"`
}

type envelope struct {
	Data any   `json:"data"`
	Meta *Meta `json:"meta,omitempty"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// OK writes { data, meta }.
func OK(w http.ResponseWriter, data any, meta *Meta) {
	writeJSON(w, http.StatusOK, envelope{Data: data, Meta: meta})
}

// Error writes { error: { code, message } }.
func Error(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]apiError{"error": {Code: code, Message: msg}})
}
