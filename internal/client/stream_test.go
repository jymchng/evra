package client

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jymchng/onlybash/internal/core"
)

// drainEvents reads events until the stream closes or ctx expires, returning
// what arrived and whether the stream terminated.
func drainEvents(t *testing.T, s *EventStream) []*core.Event {
	t.Helper()
	var got []*core.Event
	deadline := time.After(2 * time.Second)
	for {
		select {
		case ev, ok := <-s.Events:
			if !ok {
				return got
			}
			got = append(got, ev)
		case <-deadline:
			t.Fatalf("timed out after %d events", len(got))
		}
	}
}

func TestStreamEventsTwoFramesInOrder(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "text/event-stream" {
			t.Errorf("accept %q", r.Header.Get("Accept"))
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, ": ping\n\n")
		_, _ = io.WriteString(w, "data: {\"event_id\":\"e1\",\"type\":\"task.started\"}\n\n")
		_, _ = io.WriteString(w, "data: {\"event_id\":\"e2\",\"type\":\"tool.start\",\"data\":{\"tool\":\"bash\"}}\n\n")
		_, _ = io.WriteString(w, "data: {\"event_id\":\"e3\",\"type\":\"task.completed\"}\n\n")
	}))
	defer srv.Close()

	s, err := New(srv.URL).StreamEvents(context.Background(), "tsk_1")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	got := drainEvents(t, s)
	if len(got) != 3 {
		t.Fatalf("got %d events: %+v", len(got), got)
	}
	if got[0].Type != "task.started" || got[1].Type != "tool.start" || got[2].Type != "task.completed" {
		t.Fatalf("unexpected order: %v %v %v", got[0].Type, got[1].Type, got[2].Type)
	}
	if got[1].Data["tool"] != "bash" {
		t.Fatalf("payload lost: %+v", got[1])
	}
}

func TestStreamEventsCancelClosesEvents(t *testing.T) {
	t.Parallel()
	var closed atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
		_, _ = io.WriteString(w, "data: {\"type\":\"task.started\"}\n\n")
		w.(http.Flusher).Flush()
		// Block until the client disconnects.
		<-r.Context().Done()
		closed.Store(true)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	s, err := New(srv.URL).StreamEvents(ctx, "tsk_1")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case ev := <-s.Events:
		if ev.Type != "task.started" {
			t.Fatalf("event %q", ev.Type)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no first event")
	}
	cancel()
	s.Close()
	select {
	case _, ok := <-s.Events:
		if ok {
			t.Fatal("events still open after cancel")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("events channel did not close")
	}
}

func TestStreamEventsMapsErrorEnvelope(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":{"code":"not_found","message":"task not found"}}`)
	}))
	defer srv.Close()

	_, err := New(srv.URL).StreamEvents(context.Background(), "tsk_missing")
	if err == nil || !IsNotFound(err) {
		t.Fatalf("want not found, got %v", err)
	}
}
