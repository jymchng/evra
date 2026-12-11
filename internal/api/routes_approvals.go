package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/jymchng/onlybash/internal/core"
)

// approvalDecision is the body for POST /v1/approvals/{id}/decision.
type approvalDecision struct {
	Decision string `json:"decision"`
	By       string `json:"by"`
}

func (s *Server) mountApprovalRoutes(r chi.Router) {
	r.Get("/approvals", s.listApprovals)
	r.Post("/approvals/{approval_id}/decision", s.decideApproval)
	r.Post("/approvals/{approval_id}/answer", s.answerApproval)
}

// approvalAnswer is the body for POST /v1/approvals/{id}/answer.
type approvalAnswer struct {
	// Answers maps each question's text to the answer.
	Answers map[string]string `json:"answers"`
	By      string            `json:"by"`
}

// answerApproval answers a question approval (the ask_user_question tool).
// Every question needs a non-empty answer; to decline, post the "denied"
// decision instead.
func (s *Server) answerApproval(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "approval_id")
	var in approvalAnswer
	if err := decodeJSON(w, r, &in); err != nil {
		respondError(w, r, err)
		return
	}
	existing, err := s.deps.Store.GetApproval(r.Context(), id)
	if err != nil {
		respondError(w, r, err)
		return
	}
	if existing.Kind != core.ApprovalKindQuestion {
		respondError(w, r, errBadRequest("approval is not a question; use /decision"))
		return
	}
	if existing.State != core.ApprovalPending {
		respondError(w, r, errConflict("approval already "+existing.State))
		return
	}
	answers := map[string]string{}
	for _, q := range existing.Questions {
		a := strings.TrimSpace(in.Answers[q.Question])
		if a == "" {
			respondError(w, r, errBadRequest("missing answer for "+strconv.Quote(q.Question)))
			return
		}
		answers[q.Question] = a
	}
	if in.By == "" {
		in.By = "user"
	}
	if err := s.deps.Store.AnswerApproval(r.Context(), id, answers, in.By, core.Now()); err != nil {
		respondError(w, r, err)
		return
	}
	updated, err := s.deps.Store.GetApproval(r.Context(), id)
	if err != nil {
		respondError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) listApprovals(w http.ResponseWriter, r *http.Request) {
	approvals, err := s.deps.Store.ListApprovals(r.Context(),
		r.URL.Query().Get("task_id"), r.URL.Query().Get("state"))
	if err != nil {
		respondError(w, r, err)
		return
	}
	if approvals == nil {
		approvals = []*core.Approval{}
	}
	list(w, "approvals", approvals)
}

func (s *Server) decideApproval(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "approval_id")
	var in approvalDecision
	if err := decodeJSON(w, r, &in); err != nil {
		respondError(w, r, err)
		return
	}
	switch in.Decision {
	case core.ApprovalApproved, core.ApprovalDenied:
	default:
		respondError(w, r, errBadRequest("decision must be approved or denied"))
		return
	}
	if in.By == "" {
		in.By = "operator"
	}
	existing, err := s.deps.Store.GetApproval(r.Context(), id)
	if err != nil {
		respondError(w, r, err)
		return
	}
	if existing.State != core.ApprovalPending {
		respondError(w, r, errConflict("approval already "+existing.State))
		return
	}
	if err := s.deps.Store.DecideApproval(r.Context(), id, in.Decision, in.By, core.Now()); err != nil {
		respondError(w, r, err)
		return
	}
	updated, err := s.deps.Store.GetApproval(r.Context(), id)
	if err != nil {
		respondError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}
