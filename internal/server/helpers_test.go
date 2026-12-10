package server

import (
	"io"
	"log/slog"
	"os"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
