package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/jymchng/onlybash/internal/config"
	"github.com/jymchng/onlybash/internal/server"
)

func init() { serverEntrypoint = serverMain }

// serverEntrypoint is set here and consumed by the CLI dispatcher.
var serverEntrypoint func([]string) int

// runServer starts the OnlyBash API server until interrupted.
func runServer(args []string) error {
	fs := flag.NewFlagSet("server", flag.ContinueOnError)
	addr := fs.String("addr", "", "listen address (default :8080)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if *addr != "" {
		cfg.APIAddr = *addr
	}
	setupLogger(cfg)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv, err := server.New(ctx, cfg, server.Options{Version: version})
	if err != nil {
		return err
	}
	defer srv.Close()

	slog.Info("onlybash server listening",
		"addr", cfg.APIAddr,
		"transport", cfg.Transport,
		"provider", cfg.Provider,
		"executor", cfg.Executor,
		"version", version)
	return srv.ListenAndServe(ctx)
}

func setupLogger(cfg *config.Config) {
	var lvl slog.Level
	switch cfg.LogLevel {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: lvl}
	var h slog.Handler
	if cfg.LogFormat == "text" {
		h = slog.NewTextHandler(os.Stderr, opts)
	} else {
		h = slog.NewJSONHandler(os.Stderr, opts)
	}
	slog.SetDefault(slog.New(h))
}
