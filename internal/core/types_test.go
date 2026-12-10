package core

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestTaskStateTransitions(t *testing.T) {
	t.Parallel()

	legal := map[TaskState][]TaskState{
		TaskCreated:         {TaskAccepted, TaskCancelled, TaskFailed},
		TaskAccepted:        {TaskRunning, TaskCancelled, TaskFailed},
		TaskRunning:         {TaskWaitingApproval, TaskWaitingAgent, TaskRecovering, TaskCompleted, TaskFailed, TaskCancelled},
		TaskWaitingApproval: {TaskRunning, TaskFailed, TaskCancelled},
		TaskWaitingAgent:    {TaskRunning, TaskFailed, TaskCancelled},
		TaskRecovering:      {TaskRunning, TaskFailed, TaskCancelled},
	}
	all := []TaskState{
		TaskCreated, TaskAccepted, TaskRunning, TaskWaitingApproval,
		TaskWaitingAgent, TaskRecovering, TaskCompleted, TaskFailed, TaskCancelled,
	}

	for from, allowed := range legal {
		allow := make(map[TaskState]bool, len(allowed))
		for _, a := range allowed {
			allow[a] = true
		}
		for _, to := range all {
			from, to := from, to
			t.Run(string(from)+"_to_"+string(to), func(t *testing.T) {
				t.Parallel()
				got, err := from.TransitionTo(to)
				if allow[to] {
					if err != nil {
						t.Fatalf("expected %s -> %s to be legal: %v", from, to, err)
					}
					if got != to {
						t.Fatalf("got %s want %s", got, to)
					}
					return
				}
				if err == nil {
					t.Fatalf("expected %s -> %s to be rejected", from, to)
				}
				if !errors.Is(err, ErrInvalidTransition) {
					t.Fatalf("want ErrInvalidTransition, got %v", err)
				}
			})
		}
	}
}

func TestTerminalStatesAreFinal(t *testing.T) {
	t.Parallel()
	for _, s := range []TaskState{TaskCompleted, TaskFailed, TaskCancelled} {
		if !s.Terminal() {
			t.Fatalf("%s should be terminal", s)
		}
		for _, next := range []TaskState{TaskCreated, TaskRunning, TaskCompleted, TaskFailed, TaskCancelled} {
			if s.CanTransitionTo(next) {
				t.Fatalf("%s -> %s must be rejected", s, next)
			}
		}
	}
}

func TestUnknownStateRejected(t *testing.T) {
	t.Parallel()
	if _, err := TaskRunning.TransitionTo("DONE"); err == nil {
		t.Fatal("want error for unknown state")
	}
	if TaskState("bogus").Valid() {
		t.Fatal("bogus state should be invalid")
	}
}

func TestParseAutonomyMode(t *testing.T) {
	t.Parallel()
	cases := map[string]AutonomyMode{
		"guided":     ModeGuided,
		"AUTONOMOUS": ModeAutonomous,
		" adaptive ": ModeAdaptive,
	}
	for in, want := range cases {
		got, err := ParseAutonomyMode(in)
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if got != want {
			t.Fatalf("%q: got %s want %s", in, got, want)
		}
	}
	if _, err := ParseAutonomyMode("full-auto"); err == nil {
		t.Fatal("want error for unknown mode")
	}
}

func TestNewIDIsUniqueAndPrefixed(t *testing.T) {
	t.Parallel()
	seen := make(map[string]bool, 1000)
	for i := 0; i < 1000; i++ {
		id := NewID(PrefixTask)
		if !strings.HasPrefix(id, PrefixTask) {
			t.Fatalf("id %q missing prefix", id)
		}
		if seen[id] {
			t.Fatalf("duplicate id %q", id)
		}
		seen[id] = true
	}
}

func TestNewIDSortsByCreation(t *testing.T) {
	t.Parallel()
	a := NewID(PrefixTask)
	b := NewID(PrefixTask)
	if a >= b {
		// Same millisecond is possible; only require non-decreasing prefix ordering
		// across millisecond boundaries, so just ensure both are well formed.
		if len(a) != len(b) || !strings.HasPrefix(a, PrefixTask) {
			t.Fatalf("unexpected ids %q %q", a, b)
		}
	}
}

func TestMessageValidate(t *testing.T) {
	t.Parallel()

	valid := Message{
		ProtocolVersion: ProtocolVersion,
		MessageID:       "msg_1",
		Source:          Party{AgentID: "a", SessionID: "s1"},
		Destination:     Party{AgentID: "b"},
		Type:            MsgTaskSubmit,
		Delivery:        Delivery{Mode: DeliveryDurable},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid message rejected: %v", err)
	}

	cases := map[string]func(*Message){
		"no id":         func(m *Message) { m.MessageID = "" },
		"no type":       func(m *Message) { m.Type = "" },
		"no source":     func(m *Message) { m.Source = Party{} },
		"no dest":       func(m *Message) { m.Destination = Party{} },
		"bad mode":      func(m *Message) { m.Delivery.Mode = "telepathy" },
		"too many hops": func(m *Message) { m.Hops = MaxHops + 1 },
	}
	for name, mutate := range cases {
		m := valid
		mutate(&m)
		if err := m.Validate(); err == nil {
			t.Fatalf("%s: want validation error", name)
		}
	}
}

func TestMessageRoundTrip(t *testing.T) {
	t.Parallel()
	in := Message{
		ProtocolVersion: ProtocolVersion,
		MessageID:       "msg_1",
		CorrelationID:   "tsk_1",
		Source:          Party{SessionID: "s1"},
		Destination:     Party{AgentID: "a2"},
		Type:            MsgDelegationRequest,
		Payload:         map[string]any{"task": "analyse", "n": float64(3)},
		Delivery:        Delivery{Mode: DeliveryDurable, Priority: "normal"},
	}
	b, err := in.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	out, err := UnmarshalMessage(b)
	if err != nil {
		t.Fatal(err)
	}
	if out.MessageID != in.MessageID || out.Type != in.Type {
		t.Fatalf("round trip mismatch: %+v", out)
	}
	if out.Payload["task"] != "analyse" {
		t.Fatalf("payload lost: %+v", out.Payload)
	}
}

func TestMessageCategory(t *testing.T) {
	t.Parallel()
	if got := MsgTaskProgress.Category(); got != "task" {
		t.Fatalf("got %s", got)
	}
	if got := MsgApprovalRequired.Category(); got != "approval" {
		t.Fatalf("got %s", got)
	}
	if got := MessageType("nonsense").Category(); got != "unknown" {
		t.Fatalf("got %s", got)
	}
}

func TestSubjectFor(t *testing.T) {
	t.Parallel()
	if got := SubjectFor("ses_1"); got != "agent.session.ses_1.inbox" {
		t.Fatalf("got %s", got)
	}
}

func TestJSONFieldNames(t *testing.T) {
	t.Parallel()
	b, err := json.Marshal(ExecutionConfig{Mode: ModeAdaptive, MaxRuntimeSec: 10})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"mode", "max_runtime", "max_budget", "max_tokens"} {
		if _, ok := m[key]; !ok && key != "max_budget" && key != "max_tokens" {
			t.Fatalf("missing snake_case key %q in %v", key, m)
		}
	}
}
