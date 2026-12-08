// Command worker runs scheduled jobs: go run ./cmd/worker <job>
// Jobs arrive in later steps: sync-symbols (B1), update-daily-bars (B4).
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: worker <job>\njobs (coming soon): sync-symbols, update-daily-bars")
		os.Exit(2)
	}
	fmt.Fprintf(os.Stderr, "job %q is not implemented yet\n", os.Args[1])
	os.Exit(1)
}
