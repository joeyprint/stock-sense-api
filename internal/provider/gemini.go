package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"google.golang.org/genai"
)

// GeminiModel writes the AI insights (Joey, 17 Dec 2026, after a 10-stock trial: about 4 s a call).
const GeminiModel = "gemini-3.5-flash-lite"

var geminiRetryDelaySeconds = 10.0 // tests shorten it

// Usage is the token count of one Gemini call.
type Usage struct {
	InputTokens, OutputTokens int
}

// Gemini calls Google's Gemini API through the official Go SDK.
// shortcut: no limiter, the free-tier requests-a-minute of the model is not published; add one if the job hits 429s.
type Gemini struct {
	client *genai.Client
}

// NewGemini returns a client; baseURL "" means Google's endpoint (tests pass a fake server).
func NewGemini(ctx context.Context, baseURL, apiKey string) (*Gemini, error) {
	attempts, firstDelaySeconds := int32(2), geminiRetryDelaySeconds // one retry: Gemini answers 503 "high demand" at busy times
	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:     apiKey,
		Backend:    genai.BackendGeminiAPI,
		HTTPClient: &http.Client{Timeout: 60 * time.Second},
		HTTPOptions: genai.HTTPOptions{BaseURL: baseURL,
			RetryOptions: &genai.HTTPRetryOptions{Attempts: &attempts, InitialDelay: &firstDelaySeconds}},
	})
	if err != nil {
		return nil, fmt.Errorf("gemini client: %w", err)
	}
	return &Gemini{client: client}, nil
}

// Generate asks for a JSON answer that follows schema and returns its text. An answer that was
// blocked or cut off is an error, so a half-written insight is never stored.
func (gemini *Gemini) Generate(ctx context.Context, prompt string, schema *genai.Schema) (string, Usage, error) {
	response, err := gemini.client.Models.GenerateContent(ctx, GeminiModel, genai.Text(prompt),
		&genai.GenerateContentConfig{ResponseMIMEType: "application/json", ResponseSchema: schema})
	if err != nil {
		var apiErr genai.APIError
		if errors.As(err, &apiErr) {
			return "", Usage{}, fmt.Errorf("gemini: status %d %s", apiErr.Code, apiErr.Status) // message may echo the prompt
		}
		return "", Usage{}, fmt.Errorf("gemini: %w", err)
	}
	var usage Usage
	if response.UsageMetadata != nil {
		meta := response.UsageMetadata
		usage = Usage{InputTokens: int(meta.PromptTokenCount), OutputTokens: int(meta.CandidatesTokenCount + meta.ThoughtsTokenCount)}
	}
	if response.PromptFeedback != nil && response.PromptFeedback.BlockReason != "" {
		return "", usage, fmt.Errorf("gemini: prompt blocked: %s", response.PromptFeedback.BlockReason)
	}
	if len(response.Candidates) == 0 {
		return "", usage, errors.New("gemini: no answer")
	}
	if reason := response.Candidates[0].FinishReason; reason != genai.FinishReasonStop {
		return "", usage, fmt.Errorf("gemini: answer not finished: %s", reason)
	}
	return response.Text(), usage, nil
}
