package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/jymchng/onlybash/internal/core"
)

func (s *Server) mountFabricRoutes(r chi.Router) {
	r.Get("/fabric/sessions", s.fabricSessions)
	r.Post("/fabric/messages", s.fabricSend)
}

func (s *Server) fabricSessions(w http.ResponseWriter, r *http.Request) {
	if s.deps.Fabric == nil {
		list(w, "sessions", []any{})
		return
	}
	sessions, err := s.deps.Fabric.Registry().List(r.Context())
	if err != nil {
		respondError(w, r, err)
		return
	}
	if sessions == nil {
		sessions = []*core.Session{}
	}
	list(w, "sessions", sessions)
}

func (s *Server) fabricSend(w http.ResponseWriter, r *http.Request) {
	var m core.Message
	if err := decodeJSON(w, r, &m); err != nil {
		respondError(w, r, err)
		return
	}
	if m.ProtocolVersion == "" {
		m.ProtocolVersion = core.ProtocolVersion
	}
	if m.MessageID == "" {
		m.MessageID = core.NewID(core.PrefixMessage)
	}
	if m.Timestamp.IsZero() {
		m.Timestamp = core.Now()
	}
	if err := m.Validate(); err != nil {
		respondError(w, r, errUnprocessable(err.Error()))
		return
	}
	if s.deps.Fabric == nil {
		respondError(w, r, errConflict("fabric is not configured"))
		return
	}
	if err := s.deps.Fabric.Send(r.Context(), &m); err != nil {
		respondError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"message_id": m.MessageID})
}
