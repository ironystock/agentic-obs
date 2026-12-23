package main

import (
	"context"
	"os"

	"github.com/ironystock/agentic-obs/v2/internal/cli"
)

func main() {
	if err := cli.Execute(context.Background()); err != nil {
		os.Exit(1)
	}
}
