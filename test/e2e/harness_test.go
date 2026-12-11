//go:build e2e

// Package e2e exercises OnlyBash end to end with the fake model provider: a real
// HTTP server, the real store and fabric, and a scripted model. No network
// access is required.
package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jymchng/onlybash/internal/config"
	"github.com/jymchng/onlybash/internal/core"
	"github.com/jymchng/onlybash/internal/model"
	"github.com/jymchng/onlybash/internal/server"
)

// harness boots an in-process OnlyBash server with a fake provider.
type harness struct {
	t      *testing.T
	srv    *server.Server
	http   *httptest.Server
	client *http.Client
	token  string
}

func newHarness(t *testing.T) *harness { return newHarnessWith(t, nil) }

// newHarnessWithProvider boots a harness that uses a specific model provider.
func newHarnessWithProvider(t *testing.T, p model.Provider) *harness {
	t.Helper()
	cfg := &config.Config{
		APIAddr:   "127.0.0.1:0",
		MachineID: "machine-test",
		DataDir:   t.TempDir(),
		Transport: "memory",
		LeaseTTL:  30 * time.Second,
		Executor:  "local",
		Provider:  "fake",
		Model:     "fake-1",
	}
	srv, err := server.New(context.Background(), cfg, server.Options{Version: "test", Provider: p})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		ts.Close()
		_ = srv.Close()
	})
	return &harness{t: t, srv: srv, http: ts, client: ts.Client()}
}

// newHarnessWith boots a harness after letting the caller mutate the config.
func newHarnessWith(t *testing.T, mutate func(*config.Config)) *harness {
	t.Helper()
	cfg := &config.Config{
		APIAddr:   "127.0.0.1:0",
		MachineID: "machine-test",
		DataDir:   t.TempDir(),
		Transport: "memory",
		LeaseTTL:  30 * time.Second,
		Executor:  "none",
		Provider:  "fake",
		Model:     "fake-1",
	}
	if mutate != nil {
		mutate(cfg)
	}
	srv, err := server.New(context.Background(), cfg, server.Options{Version: "test"})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		ts.Close()
		_ = srv.Close()
	})
	return &harness{t: t, srv: srv, http: ts, client: ts.Client()}
}

func (h *harness) marshalRequest(method, path string, body any) (*http.Request, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, h.http.URL+path, rdr)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if h.token != "" {
		req.Header.Set("Authorization", "Bearer "+h.token)
	}
	return req, nil
}

func (h *harness) send(req *http.Request) *http.Response {
	h.t.Helper()
	resp, err := h.client.Do(req)
	if err != nil {
		h.t.Fatalf("%s %s: %v", req.Method, req.URL.Path, err)
	}
	return resp
}

func decode(resp *http.Response, out any) error {
	return json.NewDecoder(resp.Body).Decode(out)
}

// rebuild recreates the HTTP test server after mutating configuration.
func (h *harness) rebuild() {
	h.t.Helper()
	h.http.Close()
	h.http = httptest.NewServer(h.srv.Handler())
	h.client = h.http.Client()
}

func (h *harness) do(method, path string, body any, out any) int {
	h.t.Helper()
	req, err := h.marshalRequest(method, path, body)
	if err != nil {
		h.t.Fatalf("request: %v", err)
	}
	resp := h.send(req)
	defer resp.Body.Close()
	if out != nil {
		dec := json.NewDecoder(resp.Body)
		if err := dec.Decode(out); err != nil && err != io.EOF {
			h.t.Fatalf("decode %s %s: %v", method, path, err)
		}
	}
	return resp.StatusCode
}

// createApproval writes a pending approval directly through the store so the
// approval API can be exercised without driving a full runtime run.
func (h *harness) createApproval(taskID, action, detail string) string {
	h.t.Helper()
	apr := &core.Approval{
		ID:          core.NewID(core.PrefixApproval),
		TaskID:      taskID,
		Action:      action,
		Detail:      detail,
		State:       core.ApprovalPending,
		RequestedAt: core.Now(),
	}
	if err := h.srv.Store.CreateApproval(context.Background(), apr); err != nil {
		h.t.Fatalf("create approval: %v", err)
	}
	return apr.ID
}

// waitTerminal polls until the task reaches a terminal state.
func (h *harness) waitTerminal(taskID string, timeout time.Duration) (map[string]any, error) {
	deadline := time.Now().Add(timeout)
	for {
		var task map[string]any
		if code := h.do("GET", "/v1/tasks/"+taskID, nil, &task); code != 200 {
			return nil, fmt.Errorf("get task: %d", code)
		}
		if s, _ := task["state"].(string); s == "COMPLETED" || s == "FAILED" || s == "CANCELLED" {
			return task, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("task %s did not finish (state %v)", taskID, task["state"])
		}
		time.Sleep(50 * time.Millisecond)
	}
}
