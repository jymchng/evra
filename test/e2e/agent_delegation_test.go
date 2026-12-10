//go:build e2e

package e2e

import (
	"testing"
)

// TestFabricDiscovery checks the live registry view.
func TestFabricDiscovery(t *testing.T) {
	h := newHarness(t)
	agentID := h.createAgent("fabric-agent")

	var sess map[string]any
	if code := h.do("POST", "/v1/agents/"+agentID+"/sessions", map[string]any{}, &sess); code != 201 && code != 200 {
		t.Fatalf("create session: %d", code)
	}

	var view struct {
		Sessions []map[string]any `json:"sessions"`
	}
	if code := h.do("GET", "/v1/fabric/sessions", nil, &view); code != 200 {
		t.Fatalf("fabric sessions: %d", code)
	}
	if len(view.Sessions) == 0 {
		t.Fatal("expected at least one registered session")
	}
	found := false
	for _, s := range view.Sessions {
		if s["agent_id"] == agentID {
			found = true
		}
	}
	if !found {
		t.Fatalf("agent %s not in registry: %v", agentID, view.Sessions)
	}
}

// TestFabricSendEnvelope validates AMP message submission.
func TestFabricSendEnvelope(t *testing.T) {
	h := newHarness(t)
	agentID := h.createAgent("msg-agent")

	var sess map[string]any
	if code := h.do("POST", "/v1/agents/"+agentID+"/sessions", map[string]any{}, &sess); code != 201 && code != 200 {
		t.Fatalf("create session: %d", code)
	}
	sid, _ := sess["session_id"].(string)
	if sid == "" {
		sid, _ = sess["id"].(string)
	}

	msg := map[string]any{
		"protocol_version": "1.0",
		"message_id":       "msg_test_1",
		"source":           map[string]any{"agent_id": agentID},
		"destination":      map[string]any{"session_id": sid},
		"message_type":     "health.ping",
		"payload":          map[string]any{"hello": "world"},
	}
	if code := h.do("POST", "/v1/fabric/messages", msg, nil); code != 202 && code != 200 && code != 204 {
		t.Fatalf("send message: %d", code)
	}

	// Invalid envelope is rejected.
	bad := map[string]any{"message_id": "msg_bad"}
	if code := h.do("POST", "/v1/fabric/messages", bad, nil); code != 400 && code != 422 {
		t.Fatalf("invalid message: want 400/422 got %d", code)
	}
}

// TestArtifactRegistration checks artifact references round-trip.
func TestArtifactRegistration(t *testing.T) {
	h := newHarness(t)

	var art map[string]any
	code := h.do("POST", "/v1/artifacts", map[string]any{
		"uri":          "s3://bucket/report.md",
		"content_type": "text/markdown",
		"size_bytes":   2048,
		"checksum":     "sha256:abc",
	}, &art)
	if code != 201 && code != 200 {
		t.Fatalf("create artifact: %d %v", code, art)
	}
	id, _ := art["artifact_id"].(string)
	if id == "" {
		id, _ = art["id"].(string)
	}
	if id == "" {
		t.Fatalf("no artifact id in %v", art)
	}
	var got map[string]any
	if code := h.do("GET", "/v1/artifacts/"+id, nil, &got); code != 200 {
		t.Fatalf("get artifact: %d", code)
	}
	if got["uri"] != "s3://bucket/report.md" {
		t.Fatalf("artifact uri: %v", got["uri"])
	}
}
