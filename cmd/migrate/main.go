// Command migrate runs database migrations: go run ./cmd/migrate [up|down|status]
package main

import (
	"context"
	"log"
	"os"

	"stock-view-api/internal/config"
	"stock-view-api/internal/store"
)

func main() {
	cmd := "up"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if err := store.Migrate(context.Background(), cfg.DatabaseURL, cmd); err != nil {
		log.Fatal(err)
	}
}
