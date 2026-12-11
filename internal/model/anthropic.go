package model

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Anthropic is a Provider backed by the Anthropic Messages API.
type Anthropic struct {
	cfg ProviderConfig
}

// Compile-time assertion that Anthropic satisfies Provider.
var _ Provider = (*Anthropic)(nil)

// NewAnthropic builds an Anthropic Messages provider. APIKey is required and
// BaseURL defaults to https://api.anthropic.com.
func NewAnthropic(cfg ProviderConfig) (*Anthropic, error) {
	if strings.TrimSpace(cfg.APIKey) == "" {
		return nil, fmt.Errorf("anthropic: api key is required")
	}
	if strings.TrimSpace(cfg.Model) == "" {
		cfg.Model = "claude-sonnet-5-5"
	}
	return &Anthropic{cfg: cfg}, nil
}

// Name identifies the provider.
func (a *Anthropic) Name() string { return "anthropic" }

type anthropicRequest struct {
	Model       string             `json:"model"`
	MaxTokens   int                `json:"max_tokens"`
	System      []anthropicSystem  `json:"system,omitempty"`
	Messages    []anthropicMessage `json:"messages"`
	Tools       []anthropicTool    `json:"tools,omitempty"`
	Temperature float64            `json:"temperature,omitempty"`
	StopSeqs    []string           `json:"stop_sequences,omitempty"`
}

// anthropicSystem is one system prompt block. Marking the final block with
// cache_control creates a prompt-cache breakpoint covering the system prompt.
type anthropicSystem struct {
	Type         string        `json:"type"`
	Text         string        `json:"text"`
	CacheControl *cacheControl `json:"cache_control,omitempty"`
}

// cacheControl requests ephemeral prompt caching for the preceding content.
type cacheControl struct {
	Type string `json:"type"`
}

type anthropicMessage struct {
	Role    string          `json:"role"`
	Content []anthropicPart `json:"content"`
}

// anthropicPart is one content block. Only the fields relevant to its type are
// populated.
type anthropicPart struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	Content   string          `json:"content,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
}

type anthropicTool struct {
	Name         string         `json:"name"`
	Description  string         `json:"description,omitempty"`
	InputSchema  map[string]any `json:"input_schema"`
	CacheControl *cacheControl  `json:"cache_control,omitempty"`
}

type anthropicResponse struct {
	ID      string          `json:"id"`
	Model   string          `json:"model"`
	Role    string          `json:"role"`
	Content []anthropicPart `json:"content"`
	Usage   struct {
		InputTokens        int64 `json:"input_tokens"`
		OutputTokens       int64 `json:"output_tokens"`
		CacheReadTokens    int64 `json:"cache_read_input_tokens"`
		CacheCreationToken int64 `json:"cache_creation_input_tokens"`
	} `json:"usage"`
	StopReason string `json:"stop_reason"`
}

// Complete performs one Messages API turn.
func (a *Anthropic) Complete(ctx context.Context, req Request) (*Response, error) {
	body := a.buildRequest(req)
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("anthropic: encode request: %w", err)
	}
	url := endpointURL(baseURLOr(a.cfg.BaseURL, "https://api.anthropic.com"), "v1", "messages")

	client := clientOr(a.cfg.HTTPClient)
	var resp *http.Response
	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
		if err != nil {
			return nil, fmt.Errorf("anthropic: build request: %w", err)
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("x-api-key", a.cfg.APIKey)
		httpReq.Header.Set("anthropic-version", "2023-06-01")

		resp, err = client.Do(httpReq)
		if err != nil {
			if attempt < defaultRetry.attempts && ctx.Err() == nil {
				sleepBackoff(ctx, defaultRetry.backoff(attempt))
				continue
			}
			return nil, fmt.Errorf("anthropic: request: %w", err)
		}
		if isRetryableStatus(resp.StatusCode) && attempt < defaultRetry.attempts {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			sleepBackoff(ctx, defaultRetry.backoff(attempt))
			continue
		}
		break
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("anthropic: read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, anthropicError(resp.StatusCode, raw)
	}

	var out anthropicResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("anthropic: decode response: %w", err)
	}
	return fromAnthropicResponse(&out), nil
}

func (a *Anthropic) buildRequest(req Request) anthropicRequest {
	modelName := req.Model
	if modelName == "" {
		modelName = a.cfg.Model
	}
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 8192
	}
	out := anthropicRequest{
		Model:       modelName,
		MaxTokens:   maxTokens,
		Temperature: req.Temperature,
		StopSeqs:    req.Stop,
	}
	// The system prompt is static across every turn of a conversation, so it
	// is the highest-value cache breakpoint: mark it ephemeral and the provider
	// bills its tokens at the cached rate on all later turns.
	if req.System != "" {
		out.System = []anthropicSystem{{
			Type:         "text",
			Text:         req.System,
			CacheControl: &cacheControl{Type: "ephemeral"},
		}}
	}
	for _, t := range req.Tools {
		schema := t.Parameters
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		out.Tools = append(out.Tools, anthropicTool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: schema,
		})
	}
	// Tool definitions are also stable per agent; a breakpoint on the last one
	// caches the whole tool block alongside the system prompt.
	if n := len(out.Tools); n > 0 {
		out.Tools[n-1].CacheControl = &cacheControl{Type: "ephemeral"}
	}
	for _, m := range req.Messages {
		role := m.Role
		switch role {
		case RoleSystem:
			// System messages fold into the top-level system prompt.
			if len(out.System) == 0 {
				out.System = []anthropicSystem{{
					Type:         "text",
					Text:         m.Content,
					CacheControl: &cacheControl{Type: "ephemeral"},
				}}
			}
			continue
		case RoleTool:
			role = RoleUser
		case RoleAssistant:
			role = RoleAssistant
		default:
			role = RoleUser
		}
		var parts []anthropicPart
		if m.Content != "" {
			parts = append(parts, anthropicPart{Type: "text", Text: m.Content})
		}
		for _, tc := range m.ToolCalls {
			input := json.RawMessage(tc.Arguments)
			if len(input) == 0 || !json.Valid(input) {
				input = json.RawMessage(`{}`)
			}
			parts = append(parts, anthropicPart{Type: "tool_use", ID: tc.ID, Name: tc.Name, Input: input})
		}
		if m.Role == RoleTool {
			parts = []anthropicPart{{
				Type:      "tool_result",
				ToolUseID: m.ToolCallID,
				Content:   m.Content,
			}}
		}
		if len(parts) == 0 {
			parts = append(parts, anthropicPart{Type: "text", Text: ""})
		}
		out.Messages = append(out.Messages, anthropicMessage{Role: role, Content: parts})
	}
	return out
}

func fromAnthropicResponse(in *anthropicResponse) *Response {
	msg := Message{Role: RoleAssistant}
	for _, part := range in.Content {
		switch part.Type {
		case "text":
			if msg.Content != "" {
				msg.Content += "\n"
			}
			msg.Content += part.Text
		case "tool_use":
			args := "{}"
			if len(part.Input) > 0 {
				args = string(part.Input)
			}
			msg.ToolCalls = append(msg.ToolCalls, ToolCall{ID: part.ID, Name: part.Name, Arguments: args})
		}
	}
	return &Response{
		Message: msg,
		Usage: Usage{
			InputTokens:  in.Usage.InputTokens,
			OutputTokens: in.Usage.OutputTokens,
			CacheRead:    in.Usage.CacheReadTokens,
		},
		StopReason: in.StopReason,
		Model:      in.Model,
	}
}

func anthropicError(status int, body []byte) error {
	msg := strings.TrimSpace(string(body))
	if status == http.StatusTooManyRequests {
		return fmt.Errorf("anthropic: status %d: %w", status, ErrRateLimited)
	}
	if status == http.StatusBadRequest && isContextOverflow(msg) {
		return fmt.Errorf("anthropic: status %d: %s: %w", status, truncateForError(msg), ErrContextOverflow)
	}
	if status >= 400 && status < 500 {
		return fmt.Errorf("anthropic: status %d: %s: %w", status, truncateForError(msg), ErrInvalidRequest)
	}
	return fmt.Errorf("anthropic: status %d: %s", status, truncateForError(msg))
}

// sleepBackoff waits for d milliseconds or until ctx is done.
func sleepBackoff(ctx context.Context, d int) {
	t := time.NewTimer(time.Duration(d) * time.Millisecond)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

func truncateForError(s string) string {
	const max = 512
	if len(s) > max {
		return s[:max] + "..."
	}
	return s
}
