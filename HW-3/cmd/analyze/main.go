package main

import (
	"log/slog"
	"os"

	"github.com/ananas53/kpo-hw/hw-3/internal/bootstrap"
)

func main() {
	if err := bootstrap.Run("analyze"); err != nil {
		slog.Error("service stopped", "error", err)
		os.Exit(1)
	}
}
