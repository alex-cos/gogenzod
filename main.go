// Command gogenzod generates TypeScript Zod 4 schemas from Go structs.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/alex-cos/gogenzod/internal/cli"
)

// Set at build time by the Makefile.
var (
	version   = "dev"
	buildDate = "unknown"
)

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := cli.New(version + " (" + buildDate + ")").ExecuteContext(ctx); err != nil {
		return 1 // Cobra has already printed the error.
	}
	return 0
}
