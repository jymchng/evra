// Package server assembles the OnlyBash components into a runnable service: store,
// fabric, model provider, executor and the HTTP Agent API.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/jymchng/onlybash/internal/api"
	"github.com/jymchng/onlybash/internal/config"
	"github.com/jymchng/onlybash/internal/fabric"
	"github.com/jymchng/onlybash/internal/model"
	"github.com/jymchng/onlybash/internal/store"
)

// Server is the assembled OnlyBash service.
type Server struct {
	Config   *config.Config
	Store    store.Store
	Fabric   fabric.Fabric
	Provider model.Provider
	API      *api.Server
	Logger   *slog.Logger

	httpServer *http.Server
	closers    []func() error
	executor   *Executor
}

// Options control assembly, mainly for tests.
type Options struct {
	// Version is reported by the API.
	Version string
	// Store overrides the configured store (tests).
	Store store.Store
	// Fabric overrides the configured fabric (tests).
	Fabric fabric.Fabric
	// Provider overrides the configured model provider (tests).
	Provider model.Provider
	// Logger overrides the default structured logger.
	Logger *slog.Logger
}

// New assembles a Server from configuration.
func New(ctx context.Context, cfg *config.Config, opts Options) (*Server, error) {
	if cfg == nil {
		return nil, errors.New("server: nil config")
	}
	s := &Server{Config: cfg}
	if opts.Logger != nil {
		s.Logger = opts.Logger
	} else {
		s.Logger = slog.Default()
	}

	st := opts.Store
	if st == nil {
		var err error
		if cfg.DBURL != "" {
			st, err = store.OpenPostgres(ctx, cfg.DBURL)
			if err != nil {
				return nil, fmt.Errorf("open postgres: %w", err)
			}
			s.closers = append(s.closers, st.Close)
		} else {
			st = store.NewMemory()
			s.closers = append(s.closers, st.Close)
		}
	}
	s.Store = st

	fab := opts.Fabric
	if fab == nil {
		var err error
		fab, err = fabric.New(fabric.Config{
			MachineID: cfg.MachineID,
			Transport: cfg.Transport,
			NATSURL:   cfg.NATSURL,
			LeaseTTL:  cfg.LeaseTTL,
		}, st)
		if err != nil {
			s.Close()
			return nil, fmt.Errorf("fabric: %w", err)
		}
		s.closers = append(s.closers, fab.Close)
	}
	s.Fabric = fab

	if opts.Provider != nil {
		s.Provider = opts.Provider
	} else {
		p, err := model.NewFromConfig(model.ProviderConfig{
			Name:    cfg.Provider,
			Model:   cfg.Model,
			APIKey:  cfg.APIKey,
			BaseURL: cfg.BaseURL,
		})
		if err != nil {
			// A server can still serve management endpoints without a provider.
			slog.Warn("no model provider; task execution disabled", "err", err)
		} else {
			s.Provider = p
		}
	}

	apiSrv := api.New(api.Deps{
		Config:   cfg,
		Store:    s.Store,
		Fabric:   s.Fabric,
		Version:  opts.Version,
		Provider: cfg.Provider,
	})
	s.API = apiSrv
	exec := s.NewExecutor()
	s.executor = exec
	apiSrv.SetTaskExecutor(exec.Run)
	apiSrv.SetTaskCanceller(exec.Cancel)
	return s, nil
}

// Handler exposes the HTTP handler (useful for tests).
func (s *Server) Handler() http.Handler { return s.API.Handler() }

// ListenAndServe runs the HTTP server until ctx is cancelled.
func (s *Server) ListenAndServe(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.Config.APIAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", s.Config.APIAddr, err)
	}
	return s.Serve(ctx, ln)
}

// Serve runs the HTTP server on an existing listener.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	s.httpServer = &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() { errCh <- s.httpServer.Serve(ln) }()

	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = s.httpServer.Shutdown(shutCtx)
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

// DataDir returns the configured data directory, creating it if needed.
func (s *Server) DataDir() (string, error) {
	dir := s.Config.DataDir
	if dir == "" {
		dir = ".onlybash"
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return "", err
	}
	return abs, nil
}

// Close releases resources in reverse order.
func (s *Server) Close() error {
	var errs []error
	// Stop in-flight tasks first so they do not keep writing into a data
	// directory the caller may now delete.
	if s.executor != nil {
		s.executor.Close()
	}
	for i := len(s.closers) - 1; i >= 0; i-- {
		if err := s.closers[i](); err != nil {
			errs = append(errs, err)
		}
	}
	s.closers = nil
	return errors.Join(errs...)
}
