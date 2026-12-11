package api

import (
	"net/http"
	"testing"

	"github.com/jymchng/onlybash/internal/core"
	"github.com/jymchng/onlybash/internal/runtime"
)

// PATCH /v1/sessions/{id} {"permission_mode"} sets the session's mode
// (shift+tab in the TUI); unknown modes are refused.
func TestPatchSessionPermissionMode(t *testing.T) {
	t.Parallel()
	srv, _ := newTestAPI(t)
	modes := runtime.NewModes()
	srv.SetModes(modes)
	h := srv.Handler()
	agent := createTestAgent(t, h, "perm")
	rec := doReq(t, h, "POST", "/v1/agents/"+agent.ID+"/sessions", map[string]any{}, nil)
	var sess core.Session
	decodeBody(t, rec, &sess)

	rec = doReq(t, h, "PATCH", "/v1/sessions/"+sess.ID, map[string]any{"permission_mode": "plan"}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body.String())
	}
	if m, ok := modes.Get(sess.ID); !ok || m != core.PermPlan {
		t.Fatalf("mode = %q, %v", m, ok)
	}
	rec = doReq(t, h, "PATCH", "/v1/sessions/"+sess.ID, map[string]any{"permission_mode": "yolo"}, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad mode: %d %s", rec.Code, rec.Body.String())
	}
	rec = doReq(t, h, "PATCH", "/v1/sessions/"+sess.ID, map[string]any{}, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty patch: %d", rec.Code)
	}
}
