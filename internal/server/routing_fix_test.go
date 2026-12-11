package server

import (
	"context"
	"strings"
	"testing"

	"github.com/jymchng/onlybash/internal/runtime"
)

// An exact session id reaches that session even when an earlier
// recipient carries the same string as a name or alias.
func TestMatchRecipientPrefersSessionID(t *testing.T) {
	t.Parallel()
	sub := &recipient{Recipient: runtime.Recipient{Name: "Sleep and report code", Kind: "subagent", SessionID: "ses_child"}, aliases: []string{"ses_other"}}
	other := &recipient{Recipient: runtime.Recipient{Name: "onlybash-cli", Kind: "session", SessionID: "ses_other"}}
	if got := matchRecipient([]*recipient{sub, other}, "ses_other"); got != other {
		t.Fatalf("matched %+v, want the session ses_other", got)
	}
	if got := matchRecipient([]*recipient{sub, other}, "sleep and"); got != sub {
		t.Fatalf("prefix match = %+v", got)
	}
}

// task refuses a session or task id as agent_id instead of spawning a
// subagent named after it.
func TestDelegatorRefusesNonAgentIDs(t *testing.T) {
	srv, exec := executorHarness(t, nil)
	_, task := seedAgentAndTask(t, srv, "delegate please")
	d := &delegator{exec: exec, parent: task}
	for _, ref := range []string{"ses_mxjb5idp0bcc0142534ed591", "tsk_abc"} {
		_, err := d.Delegate(context.Background(), ref, "x")
		if err == nil || !strings.Contains(err.Error(), "not an agent") {
			t.Fatalf("%s: err = %v", ref, err)
		}
	}
	if n := spawnCount(t, srv); n != 0 {
		t.Fatalf("spawned %d agents, want 0", n)
	}
}
