package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jymchng/onlybash/internal/config"
)

func testConfig(t *testing.T) *config.Config {
	t.Helper()
	return &config.Config{
		APIAddr:   "127.0.0.1:0",
		MachineID: "machine-test",
		DataDir:   t.TempDir(),
		Transport: "memory",
		LeaseTTL:  30 * time.Second,
		Executor:  "none",
		Provider:  "fake",
		Model:     "fake-1",
	}
}

func TestDataDirCreatesDirectory(t *testing.T) {
	cfg := testConfig(t)
	s := &Server{Config: cfg}
	dir, err := s.DataDir()
	if err != nil {
		t.Fatalf("DataDir: %v", err)
	}
	if dir == "" {
		t.Fatal("empty data dir")
	}
	// Second call is idempotent.
	if _, err := s.DataDir(); err != nil {
		t.Fatalf("DataDir second call: %v", err)
	}
}

func TestFirstNonEmpty(t *testing.T) {
	t.Parallel()
	if got := firstNonEmpty("", "", "x", "y"); got != "x" {
		t.Fatalf("got %q", got)
	}
	if got := firstNonEmpty(); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestAssembleServer(t *testing.T) {
	cfg := testConfig(t)
	srv, err := New(context.Background(), cfg, Options{Version: "test"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer srv.Close()

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatalf("healthz: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz status %d", resp.StatusCode)
	}
}
