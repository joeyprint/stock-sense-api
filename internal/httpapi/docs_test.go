package httpapi

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"stock-sense-api/internal/insight"
	"stock-sense-api/internal/signals"
)

// TestSignalEnums keeps the openapi.yaml enums equal to the Go constants.
func TestSignalEnums(t *testing.T) {
	enum := func(schema string) []string {
		found := regexp.MustCompile(`(?m)^    ` + schema + `:\n(?:      .*\n)*?      enum: \[(.*)\]`).FindSubmatch(openapiSpec)
		if found == nil {
			t.Fatalf("no enum for %s in openapi.yaml", schema)
		}
		return strings.Split(string(found[1]), ", ")
	}
	var labels, codes []string
	for _, label := range signals.Labels {
		labels = append(labels, string(label))
	}
	for _, code := range signals.Codes {
		codes = append(codes, string(code))
	}
	if got := enum("SignalLabel"); !slices.Equal(got, labels) {
		t.Errorf("SignalLabel enum %v, Go constants %v", got, labels)
	}
	if got := enum("SignalReasonCode"); !slices.Equal(got, codes) {
		t.Errorf("SignalReasonCode enum %v, Go constants %v", got, codes)
	}
	for schema, values := range map[string][]string{
		"InsightImportance": names(insight.Importances),
		"InsightStance":     names(insight.Stances),
		"InsightHighlight":  names(insight.Highlights),
	} {
		if got := enum(schema); !slices.Equal(got, values) {
			t.Errorf("%s enum %v, Go constants %v", schema, got, values)
		}
	}
}

func names[Value ~string](values []Value) []string {
	result := make([]string, len(values))
	for index, value := range values {
		result[index] = string(value)
	}
	return result
}
