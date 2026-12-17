package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"stock-sense-api/internal/config"
	"stock-sense-api/internal/insight"
	"stock-sense-api/internal/store"
)

func TestRunInOrderStopsAtFirstFailure(t *testing.T) {
	var ran []string
	step := func(name string, err error) namedJob {
		return namedJob{name, func(context.Context, config.Config, *store.Store, *slog.Logger) error {
			ran = append(ran, name)
			return err
		}}
	}
	err := runInOrder(context.Background(), config.Config{}, nil, slog.Default(), []namedJob{
		step("sync-symbols", nil), step("update-dollar-volume", errors.New("alpaca 500")), step("update-daily-bars", nil),
	})
	if err == nil || err.Error() != "update-dollar-volume: alpaca 500" {
		t.Fatalf("err = %v", err)
	}
	if want := []string{"sync-symbols", "update-dollar-volume"}; !reflect.DeepEqual(ran, want) {
		t.Fatalf("ran %v, want %v", ran, want)
	}
}

func TestLogInsightResult(t *testing.T) {
	failures := func(count int) []error {
		errs := make([]error, count)
		for index := range errs {
			errs[index] = fmt.Errorf("insight S%d: gemini: status 503", index)
		}
		return errs
	}
	testCases := []struct {
		name      string
		result    insight.JobResult
		marketErr error
		wantError bool
	}{
		{"one of twenty failed", insight.JobResult{Written: 19, Failures: failures(1)}, nil, false},
		{"half failed", insight.JobResult{Written: 11, Failures: failures(10)}, errors.New("market"), false}, // 11 of 22
		{"all failed", insight.JobResult{Failures: failures(20)}, errors.New("market"), true},
		{"nothing to do", insight.JobResult{Skipped: 20}, nil, false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var logs strings.Builder
			logInsightResult(slog.New(slog.NewTextHandler(&logs, nil)), testCase.result, testCase.marketErr == nil, testCase.marketErr)
			if got := strings.Contains(logs.String(), "level=ERROR"); got != testCase.wantError {
				t.Errorf("error logged = %v, want %v\n%s", got, testCase.wantError, logs.String())
			}
			if strings.Contains(logs.String(), "level=WARN") {
				t.Error("a failed stock must not log a warning: B9 would email every day")
			}
		})
	}
}
