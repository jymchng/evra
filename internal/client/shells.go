package client

import (
	"context"
	"net/url"
	"time"
)

// Shell is a background shell (GET /v1/sessions/{id}/shells, GET
// /v1/shells/{id}).
type Shell struct {
	ID          string     `json:"id"`
	SessionID   string     `json:"session_id"`
	TaskID      string     `json:"task_id"`
	ToolCallID  string     `json:"tool_call_id,omitempty"`
	Command     string     `json:"command"`
	Description string     `json:"description,omitempty"`
	State       string     `json:"state"` // running | completed | failed | killed
	Background  bool       `json:"background"`
	ExitCode    *int       `json:"exit_code,omitempty"`
	StartedAt   time.Time  `json:"started_at"`
	EndedAt     *time.Time `json:"ended_at,omitempty"`
	Notified    bool       `json:"notified"`
	Output      string     `json:"output,omitempty"`
	Truncated   bool       `json:"output_truncated,omitempty"`
}

// Title is the description, else the command.
func (s Shell) Title() string {
	if s.Description != "" {
		return s.Description
	}
	return s.Command
}

// ListShells returns a session's shells, oldest first.
func (c *Client) ListShells(ctx context.Context, sessionID string) ([]Shell, error) {
	var out struct {
		Shells []Shell `json:"shells"`
	}
	if err := c.do(ctx, "GET", "/v1/sessions/"+url.PathEscape(sessionID)+"/shells", nil, &out); err != nil {
		return nil, err
	}
	return out.Shells, nil
}

// GetShell returns one shell with its output.
func (c *Client) GetShell(ctx context.Context, id string) (*Shell, error) {
	var out Shell
	if err := c.do(ctx, "GET", "/v1/shells/"+url.PathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// KillShell stops a shell.
func (c *Client) KillShell(ctx context.Context, id string) error {
	return c.do(ctx, "POST", "/v1/shells/"+url.PathEscape(id)+"/kill", nil, nil)
}

// BackgroundTask moves the shells a task's turn is waiting on to the
// background (ctrl+b) and returns how many moved.
func (c *Client) BackgroundTask(ctx context.Context, taskID string) (int, error) {
	var out struct {
		Backgrounded int `json:"backgrounded"`
	}
	err := c.do(ctx, "POST", "/v1/tasks/"+url.PathEscape(taskID)+"/background", nil, &out)
	return out.Backgrounded, err
}

// GoalCheck is a /goal verdict.
type GoalCheck struct {
	Met    bool   `json:"met"`
	Reason string `json:"reason"`
	Tokens int64  `json:"tokens"`
}

// CheckGoal asks whether the session's conversation has met goal.
func (c *Client) CheckGoal(ctx context.Context, sessionID, goal string) (*GoalCheck, error) {
	var out GoalCheck
	if err := c.do(ctx, "POST", "/v1/sessions/"+url.PathEscape(sessionID)+"/goal/check", map[string]string{"goal": goal}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
