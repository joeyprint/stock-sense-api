package main

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"testing"

	"stock-sense-api/internal/config"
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
