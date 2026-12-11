package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/jymchng/onlybash/internal/config"
	"github.com/jymchng/onlybash/internal/runtime"
	"github.com/jymchng/onlybash/internal/store"
)

// SessionCompactor summarises a session's transcript in place (see
// runtime.Compact). instructions, if any, steer the summary.
type SessionCompactor func(ctx context.Context, sessionID, instructions string) (*runtime.CompactResult, error)

// SetSessionCompactor installs the handler for POST /v1/sessions/{id}/compact.
func (s *Server) SetSessionCompactor(fn SessionCompactor) { s.compact = fn }

// compactBody is the optional body for POST /v1/sessions/{id}/compact.
type compactBody struct {
	Instructions string `json:"instructions"`
}

func (s *Server) compactSession(w http.ResponseWriter, r *http.Request) {
	if config.CompactDisabled() {
		respondError(w, r, errConflict("compaction is turned off (DISABLE_COMPACT)"))
		return
	}
	id := pathID(r, "session_id")
	if _, err := s.deps.Store.GetSession(r.Context(), id); err != nil {
		respondError(w, r, err)
		return
	}
	var in compactBody
	if r.ContentLength > 0 {
		if err := decodeJSON(w, r, &in); err != nil {
			respondError(w, r, err)
			return
		}
	}
	if s.compact == nil {
		respondError(w, r, &apiError{Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "compaction is not available on this server"})
		return
	}
	// A running task owns the transcript; compacting under it would race
	// its writes. The run compacts itself when it needs to.
	tasks, err := s.deps.Store.ListTasks(r.Context(), store.TaskFilter{SessionID: id})
	if err != nil {
		respondError(w, r, err)
		return
	}
	for _, t := range tasks {
		if !t.State.Terminal() {
			respondError(w, r, errConflict("a task is still running in this session; wait for it to finish"))
			return
		}
	}
	res, err := s.compact(r.Context(), id, in.Instructions)
	if errors.Is(err, runtime.ErrNothingToCompact) {
		respondError(w, r, errConflict(err.Error()))
		return
	}
	if err != nil {
		respondError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// GoalChecker judges a /goal condition against a session's transcript.
type GoalChecker func(ctx context.Context, sessionID, goal string) (*runtime.GoalCheck, error)

// SetGoalChecker installs the handler for POST /v1/sessions/{id}/goal/check.
func (s *Server) SetGoalChecker(fn GoalChecker) { s.goalCheck = fn }

type goalBody struct {
	Goal string `json:"goal"`
}

func (s *Server) checkGoal(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "session_id")
	if _, err := s.deps.Store.GetSession(r.Context(), id); err != nil {
		respondError(w, r, err)
		return
	}
	var in goalBody
	if err := decodeJSON(w, r, &in); err != nil {
		respondError(w, r, err)
		return
	}
	if in.Goal == "" {
		respondError(w, r, errBadRequest("goal is required"))
		return
	}
	if s.goalCheck == nil {
		respondError(w, r, &apiError{Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "goal checks are not available on this server"})
		return
	}
	res, err := s.goalCheck(r.Context(), id, in.Goal)
	if err != nil {
		respondError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
