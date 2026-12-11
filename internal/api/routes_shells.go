package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/jymchng/onlybash/internal/runtime"
)

// ShellList is the GET /v1/sessions/{session_id}/shells response.
type ShellList struct {
	Shells []runtime.ShellInfo `json:"shells"`
}

// SetShells installs the background-shell registry the shell routes serve.
func (s *Server) SetShells(r *runtime.Shells) { s.shells = r }

func (s *Server) mountShellRoutes(r chi.Router) {
	r.Get("/sessions/{session_id}/shells", func(w http.ResponseWriter, r *http.Request) {
		out := ShellList{Shells: []runtime.ShellInfo{}}
		if s.shells != nil {
			out.Shells = s.shells.List(chi.URLParam(r, "session_id"))
		}
		writeJSON(w, http.StatusOK, out)
	})
	r.Get("/shells/{shell_id}", func(w http.ResponseWriter, r *http.Request) {
		if s.shells == nil {
			respondError(w, r, errNotFound("shell"))
			return
		}
		info, ok := s.shells.Get(chi.URLParam(r, "shell_id"))
		if !ok {
			respondError(w, r, errNotFound("shell"))
			return
		}
		writeJSON(w, http.StatusOK, info)
	})
	r.Post("/shells/{shell_id}/kill", func(w http.ResponseWriter, r *http.Request) {
		if s.shells == nil {
			respondError(w, r, errNotFound("shell"))
			return
		}
		info, ok := s.shells.Get(chi.URLParam(r, "shell_id"))
		if !ok {
			respondError(w, r, errNotFound("shell"))
			return
		}
		info, _ = s.shells.Kill(info.ID) // an ended shell is left as it is
		writeJSON(w, http.StatusOK, info)
	})
	// ctrl+b: move the shells the task's turn is waiting on to the background.
	r.Post("/tasks/{task_id}/background", func(w http.ResponseWriter, r *http.Request) {
		n := 0
		if s.shells != nil {
			n = s.shells.Background(chi.URLParam(r, "task_id"))
		}
		writeJSON(w, http.StatusOK, map[string]int{"backgrounded": n})
	})
}
