package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"google.golang.org/genai"
)

func TestGeminiGenerate(t *testing.T) {
	geminiRetryDelaySeconds = 0.01
	answer := func(finishReason string) string {
		return `{"candidates":[{"content":{"role":"model","parts":[{"text":"{\"summary\":\"ok\"}"}]},"finishReason":"` + finishReason + `"}],
			"usageMetadata":{"promptTokenCount":3300,"candidatesTokenCount":330,"thoughtsTokenCount":20}}`
	}
	testCases := []struct {
		name     string
		statuses []int // one per attempt
		body     string
		wantText string
		wantErr  string
		calls    int32
	}{
		{"answer", []int{200}, answer("STOP"), `{"summary":"ok"}`, "", 1},
		{"cut off", []int{200}, answer("MAX_TOKENS"), "", "not finished: MAX_TOKENS", 1},
		{"blocked", []int{200}, `{"promptFeedback":{"blockReason":"SAFETY"}}`, "", "blocked: SAFETY", 1},
		{"no answer", []int{200}, `{"candidates":[]}`, "", "no answer", 1},
		{"quota, no message leaked", []int{429, 429}, `{"error":{"code":429,"message":"secret prompt echo","status":"RESOURCE_EXHAUSTED"}}`, "", "status 429 RESOURCE_EXHAUSTED", 2},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var calls atomic.Int32
			fakeGemini := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				call := calls.Add(1)
				if !strings.HasSuffix(r.URL.Path, "/models/"+GeminiModel+":generateContent") || r.Header.Get("x-goog-api-key") != "key" {
					t.Errorf("unexpected request %s", r.URL.Path)
				}
				var request struct {
					GenerationConfig struct {
						ResponseMimeType string         `json:"responseMimeType"`
						ResponseSchema   map[string]any `json:"responseSchema"`
					} `json:"generationConfig"`
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.GenerationConfig.ResponseMimeType != "application/json" || request.GenerationConfig.ResponseSchema == nil {
					t.Errorf("JSON output not requested: %+v %v", request, err)
				}
				w.WriteHeader(testCase.statuses[min(int(call), len(testCase.statuses))-1])
				_, _ = w.Write([]byte(testCase.body))
			}))
			defer fakeGemini.Close()
			gemini, err := NewGemini(context.Background(), fakeGemini.URL, "key")
			if err != nil {
				t.Fatal(err)
			}

			text, usage, err := gemini.Generate(context.Background(), "prompt", &genai.Schema{Type: genai.TypeObject})
			if testCase.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), testCase.wantErr) || strings.Contains(err.Error(), "secret") {
					t.Fatalf("err = %v, want it to contain %q", err, testCase.wantErr)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if text != testCase.wantText || calls.Load() != testCase.calls {
				t.Errorf("text = %q after %d calls", text, calls.Load())
			}
			if testCase.wantErr == "" && usage != (Usage{InputTokens: 3300, OutputTokens: 350}) {
				t.Errorf("usage = %+v", usage)
			}
		})
	}
}
