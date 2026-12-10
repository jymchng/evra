package core

import (
	"encoding/json"
	"fmt"
	"time"
)

// MessageType enumerates the AMP message categories.
type MessageType string

const (
	MsgSessionCreated   MessageType = "session.created"
	MsgSessionStatus    MessageType = "session.status"
	MsgSessionHeartbeat MessageType = "session.heartbeat"
	MsgSessionPause     MessageType = "session.pause"
	MsgSessionResume    MessageType = "session.resume"
	MsgSessionClose     MessageType = "session.close"

	MsgTaskSubmit    MessageType = "task.submit"
	MsgTaskAccepted  MessageType = "task.accepted"
	MsgTaskProgress  MessageType = "task.progress"
	MsgTaskResult    MessageType = "task.result"
	MsgTaskCompleted MessageType = "task.completed"
	MsgTaskFailed    MessageType = "task.failed"
	MsgTaskCancel    MessageType = "task.cancel"

	MsgDelegationRequest  MessageType = "task.delegation.request"
	MsgDelegationResponse MessageType = "task.delegation.response"
	MsgDelegationCancel   MessageType = "task.delegation.cancel"

	MsgMemoryUpdated MessageType = "memory.updated"

	MsgArtifactCreated   MessageType = "artifact.created"
	MsgArtifactAvailable MessageType = "artifact.available"

	MsgApprovalRequired MessageType = "action.approval_required"
	MsgApprovalDecision MessageType = "action.approval_decision"

	MsgHealthPing MessageType = "health.ping"
	MsgHealthPong MessageType = "health.pong"
)

// MessageCategory groups message types.
func (m MessageType) Category() string {
	switch m {
	case MsgSessionCreated, MsgSessionStatus, MsgSessionHeartbeat,
		MsgSessionPause, MsgSessionResume, MsgSessionClose:
		return "lifecycle"
	case MsgTaskSubmit, MsgTaskAccepted, MsgTaskProgress, MsgTaskResult,
		MsgTaskCompleted, MsgTaskFailed, MsgTaskCancel:
		return "task"
	case MsgDelegationRequest, MsgDelegationResponse, MsgDelegationCancel:
		return "delegation"
	case MsgMemoryUpdated:
		return "memory"
	case MsgArtifactCreated, MsgArtifactAvailable:
		return "artifacts"
	case MsgApprovalRequired, MsgApprovalDecision:
		return "approval"
	case MsgHealthPing, MsgHealthPong:
		return "health"
	}
	return "unknown"
}

// Party is the identity and location of a message sender or receiver.
type Party struct {
	AgentID   string `json:"agent_id,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	MachineID string `json:"machine_id,omitempty"`
}

// Delivery describes how a message should be delivered.
type Delivery struct {
	Mode      string    `json:"mode"`     // best_effort | durable
	Priority  string    `json:"priority"` // low | normal | high
	ExpiresAt time.Time `json:"expires_at,omitempty"`
	DryRun    bool      `json:"dry_run,omitempty"`
}

// Delivery modes.
const (
	DeliveryBestEffort = "best_effort"
	DeliveryDurable    = "durable"
)

// Message is the AMP envelope that travels over UDS, NATS, gRPC or an A2A
// adapter. It is the single currency of the session fabric.
type Message struct {
	ProtocolVersion string         `json:"protocol_version"`
	MessageID       string         `json:"message_id"`
	CorrelationID   string         `json:"correlation_id,omitempty"`
	Source          Party          `json:"source"`
	Destination     Party          `json:"destination"`
	Type            MessageType    `json:"message_type"`
	Payload         map[string]any `json:"payload,omitempty"`
	Delivery        Delivery       `json:"delivery"`
	Timestamp       time.Time      `json:"timestamp"`
	// IdempotencyKey makes at-least-once delivery safe to replay.
	IdempotencyKey string `json:"idempotency_key,omitempty"`
	// Hops records delegation/routing hops for loop protection.
	Hops int `json:"hops,omitempty"`
}

// MaxHops bounds delegation chains to prevent routing loops.
const MaxHops = 16

// Validate checks the envelope for structural correctness.
func (m *Message) Validate() error {
	if m.MessageID == "" {
		return fmt.Errorf("message_id is required")
	}
	if m.Type == "" {
		return fmt.Errorf("message_type is required")
	}
	if m.Source.SessionID == "" && m.Source.AgentID == "" {
		return fmt.Errorf("source agent_id or session_id is required")
	}
	if m.Destination.SessionID == "" && m.Destination.AgentID == "" {
		return fmt.Errorf("destination agent_id or session_id is required")
	}
	if m.Hops > MaxHops {
		return fmt.Errorf("message exceeded max hops (%d)", MaxHops)
	}
	if m.Delivery.Mode != "" && m.Delivery.Mode != DeliveryDurable && m.Delivery.Mode != DeliveryBestEffort {
		return fmt.Errorf("unknown delivery mode %q", m.Delivery.Mode)
	}
	return nil
}

// Marshal encodes the message as JSON.
func (m *Message) Marshal() ([]byte, error) { return json.Marshal(m) }

// UnmarshalMessage decodes a JSON-encoded AMP envelope.
func UnmarshalMessage(b []byte) (*Message, error) {
	var m Message
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// SubjectFor returns the NATS subject for a session inbox.
func SubjectFor(sessionID string) string {
	return "agent.session." + sessionID + ".inbox"
}

// BroadcastSubject returns the subject used for task lifecycle events.
func BroadcastSubject(t MessageType) string { return string(t) }
