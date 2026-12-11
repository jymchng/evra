package runtime

// send_message, Claude Code's SendMessage: write to another agent — one of
// this run's subagents, the agent that spawned this one, or another session
// on this machine. A busy recipient reads it before its next model call; an
// idle one starts a turn to answer it.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jymchng/onlybash/internal/model"
)

// Recipient is an agent send_message can reach.
type Recipient struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"` // subagent, parent or session
	SessionID string `json:"session_id"`
	State     string `json:"state,omitempty"` // busy or idle
}

// Delivery reports what became of a message.
type Delivery struct {
	To        string `json:"to"`
	SessionID string `json:"session_id"`
	// Status is "queued" (the recipient is working and reads it before its
	// next model call) or "started" (it was idle; a turn started for it).
	Status string `json:"status"`
	TaskID string `json:"task_id,omitempty"`
}

// Messenger delivers send_message's messages; the server provides it.
type Messenger interface {
	Recipients(ctx context.Context) ([]Recipient, error)
	Send(ctx context.Context, to, message string) (*Delivery, error)
}

type sendMessageArgs struct {
	To      string `json:"to"`
	Message string `json:"message"`
}

func sendMessageTool(cfg *Config) tool {
	return tool{
		schema: model.ToolSchema{
			Name: "send_message",
			Description: "Send a message to another agent: one of your subagents, the agent that started you, or another OnlyBash session on this machine.\n" +
				"- Call it without `to` to list who you can message, with their names and whether they are busy.\n" +
				"- A busy recipient reads the message before its next step; an idle one starts working on it at once. The message tells it how to reply to you.\n" +
				"- Use it to steer a running subagent, to hand work to another session, or to answer a message you received. Do not wait or poll for a reply: replies arrive as messages.\n" +
				"- Reply only when the sender needs an answer; never just to acknowledge or thank, or two agents will message each other forever.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"to":      stringSchema("The recipient: a name or session id from the list (call without `to` to see it)."),
					"message": stringSchema("The message. It should stand on its own: the recipient does not see your conversation."),
				},
			},
		},
		exec: func(ctx context.Context, raw json.RawMessage) toolResult {
			var args sendMessageArgs
			if err := decodeArgs(raw, &args); err != nil {
				return errorResult("%v", err)
			}
			if strings.TrimSpace(args.To) == "" {
				list, err := cfg.Messenger.Recipients(ctx)
				if err != nil {
					return errorResult("list recipients: %v", err)
				}
				return toolResult{Data: map[string]any{"recipients": list, "count": len(list)}}
			}
			if strings.TrimSpace(args.Message) == "" {
				return errorResult("message is required")
			}
			d, err := cfg.Messenger.Send(ctx, strings.TrimSpace(args.To), args.Message)
			if err != nil {
				return errorResult("%v", err)
			}
			return toolResult{Data: map[string]any{"to": d.To, "session_id": d.SessionID, "status": d.Status, "task_id": d.TaskID}}
		},
	}
}

// MessageText frames a message for its recipient, saying who sent it and
// how to answer.
func MessageText(fromName, fromSession, message string) string {
	return fmt.Sprintf("Message from %s (session %s). If it asks for an answer, reply with send_message to=%q.\n\n%s", fromName, fromSession, fromSession, message)
}
