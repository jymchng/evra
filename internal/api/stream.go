package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// ssePollInterval is how often the stream polls the store for new events.
var ssePollInterval = 250 * time.Millisecond

// ssePingInterval is the keep-alive comment interval.
var ssePingInterval = 15 * time.Second

// streamTaskEvents streams task events as Server-Sent Events.
func (s *Server) streamTaskEvents(w http.ResponseWriter, r *http.Request) {
	taskID := pathID(r, "task_id")
	task, err := s.deps.Store.GetTask(r.Context(), taskID)
	if err != nil {
		respondError(w, r, err)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		respondError(w, r, errBadRequest("streaming unsupported by this server"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ctx := r.Context()
	var lastSeq int64
	// Replay any events already recorded.
	lastSeq = s.replayEvents(ctx, w, flusher, taskID, lastSeq)

	if task.State.Terminal() {
		return
	}

	poll := time.NewTicker(ssePollInterval)
	defer poll.Stop()
	ping := time.NewTicker(ssePingInterval)
	defer ping.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case <-poll.C:
			lastSeq = s.replayEvents(ctx, w, flusher, taskID, lastSeq)
			current, err := s.deps.Store.GetTask(ctx, taskID)
			if err != nil {
				return
			}
			if current.State.Terminal() {
				// Drain any final events appended between polls.
				s.replayEvents(ctx, w, flusher, taskID, lastSeq)
				flusher.Flush()
				return
			}
		}
	}
}

// replayEvents writes events after afterSeq and returns the new cursor.
func (s *Server) replayEvents(ctx context.Context, w http.ResponseWriter, flusher http.Flusher, taskID string, afterSeq int64) int64 {
	events, err := s.deps.Store.ListEvents(ctx, taskID, afterSeq, 0)
	if err != nil {
		return afterSeq
	}
	cursor := afterSeq
	for _, ev := range events {
		b, merr := json.Marshal(ev)
		if merr != nil {
			continue
		}
		fmt.Fprintf(w, "data: %s\n\n", b)
		cursor = ev.Seq
	}
	if len(events) > 0 {
		flusher.Flush()
	}
	return cursor
}
