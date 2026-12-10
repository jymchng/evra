//go:build e2e

package e2e

import "testing"

// TestApprovalDecision covers listing and deciding an approval.
func TestApprovalDecision(t *testing.T) {
	h := newHarness(t)

	// Fabricate an approval through the store so the API surface is tested
	// independently of the runtime's approval path.
	apr := h.createApproval("tsk_demo", "bash", "rm -rf build/")

	var list struct {
		Approvals []map[string]any `json:"approvals"`
	}
	if code := h.do("GET", "/v1/approvals?state=pending", nil, &list); code != 200 {
		t.Fatalf("list approvals: %d", code)
	}
	if len(list.Approvals) == 0 {
		t.Fatal("expected a pending approval")
	}

	if code := h.do("POST", "/v1/approvals/"+apr+"/decision", map[string]any{
		"decision": "approved", "by": "operator",
	}, nil); code != 200 && code != 204 {
		t.Fatalf("decide approval: %d", code)
	}

	var got map[string]any
	if code := h.do("GET", "/v1/approvals?task_id=tsk_demo", nil, &got); code != 200 {
		t.Fatalf("get approval: %d", code)
	}

	// A second decision conflicts.
	if code := h.do("POST", "/v1/approvals/"+apr+"/decision", map[string]any{
		"decision": "denied", "by": "operator",
	}, nil); code != 409 {
		t.Fatalf("decide twice: want 409 got %d", code)
	}
}

// TestInvalidDecisionRejected checks input validation.
func TestInvalidDecisionRejected(t *testing.T) {
	h := newHarness(t)
	apr := h.createApproval("tsk_demo2", "bash", "sudo rm -rf /")
	if code := h.do("POST", "/v1/approvals/"+apr+"/decision", map[string]any{
		"decision": "maybe",
	}, nil); code != 400 && code != 422 {
		t.Fatalf("invalid decision: want 400/422 got %d", code)
	}
}
