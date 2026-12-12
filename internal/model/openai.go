package model

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// OpenAI is a Provider backed by the OpenAI chat-completions API. It works
// against any OpenAI-compatible base URL.
type OpenAI struct {
	cfg ProviderConfig
}

// Compile-time assertion that OpenAI satisfies Provider.
var _ Provider = (*OpenAI)(nil)

// NewOpenAI builds a chat-completions provider. BaseURL defaults to
// https://api.openai.com; APIKey is optional so that local compatible servers
// can run without authentication.
func NewOpenAI(cfg ProviderConfig) (*OpenAI, error) {
	// No built-in model: see NewAnthropic.
	return &OpenAI{cfg: cfg}, nil
}

// Name identifies the provider.
func (o *OpenAI) Name() string { return "openai" }

type openAIRequest struct {
	Model       string          `json:"model"`
	Messages    []openAIMessage `json:"messages"`
	Tools       []openAITool    `json:"tools,omitempty"`
	MaxTokens   int             `json:"max_completion_tokens,omitempty"`
	Temperature float64         `json:"temperature,omitempty"`
	Stop        []string        `json:"stop,omitempty"`
	// ReasoningEffort is low, medium or high (reasoning models).
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
	// PromptCacheKey routes requests of one conversation to the same cache
	// (OpenAI, Azure).
	PromptCacheKey string `json:"prompt_cache_key,omitempty"`
}

type openAIMessage struct {
	Role string `json:"role"`
	// Content is a string, or []openAIPart when a cache breakpoint is set.
	Content    any              `json:"content,omitempty"`
	ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
	Name       string           `json:"name,omitempty"`
}

// openAIPart is a text content part; gateways that front Anthropic or Gemini
// (OpenRouter and similar) read cache_control on it.
type openAIPart struct {
	Type         string        `json:"type"`
	Text         string        `json:"text"`
	CacheControl *cacheControl `json:"cache_control,omitempty"`
}

type openAIToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type openAITool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string         `json:"name"`
		Description string         `json:"description,omitempty"`
		Parameters  map[string]any `json:"parameters"`
	} `json:"function"`
}

type openAIResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		Message struct {
			Role      string           `json:"role"`
			Content   string           `json:"content"`
			ToolCalls []openAIToolCall `json:"tool_calls"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int64 `json:"prompt_tokens"`
		CompletionTokens int64 `json:"completion_tokens"`
		CacheReadTokens  int64 `json:"cache_read_input_tokens"`
		// OpenAI-compatible servers report cached prompt tokens here.
		PromptTokensDetails struct {
			CachedTokens int64 `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
		// Some gateways (including the local proxy) use this key instead.
		CacheReadInputTokens int64 `json:"cache_read_input_tokens_detail"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    string `json:"code"`
	} `json:"error"`
}

// cachedTokens picks the first non-zero cached-token count; providers disagree
// on which field carries it.
func cachedTokens(candidates ...int64) int64 {
	for _, n := range candidates {
		if n > 0 {
			return n
		}
	}
	return 0
}

// Complete performs one chat-completions turn.
func (o *OpenAI) Complete(ctx context.Context, req Request) (*Response, error) {
	body := o.buildRequest(req)
	if body.Model == "" {
		return nil, errNoModel(o.cfg.Name)
	}
	payload, err := json.Marshal(body)
	payload = withExtraBody(payload)
	if err != nil {
		return nil, fmt.Errorf("openai: encode request: %w", err)
	}
	url := o.cfg.openaiURL("chat/completions")

	client := clientOr(o.cfg.HTTPClient)
	var resp *http.Response
	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
		if err != nil {
			return nil, fmt.Errorf("openai: build request: %w", err)
		}
		httpReq.Header.Set("Content-Type", "application/json")
		o.cfg.setAuth(httpReq, "Authorization", true)
		if key := req.Cache.Key; key != "" && !req.Cache.Disabled && o.cfg.PromptCache != CacheOff && strings.Contains(url, "api.x.ai") {
			// xAI routes a conversation to its cache by this header.
			httpReq.Header.Set("x-grok-conv-id", key)
		}

		resp, err = client.Do(httpReq)
		if err != nil {
			if attempt < defaultRetry.attempts && ctx.Err() == nil {
				sleepBackoff(ctx, defaultRetry.backoff(attempt))
				continue
			}
			return nil, fmt.Errorf("openai: request: %w", err)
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
		return nil, fmt.Errorf("openai: read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, openAIError(resp.StatusCode, raw)
	}

	var out openAIResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("openai: decode response: %w", err)
	}
	if out.Error != nil {
		return nil, fmt.Errorf("openai: %s: %w", out.Error.Message, ErrInvalidRequest)
	}
	if len(out.Choices) == 0 {
		return nil, fmt.Errorf("openai: empty choices: %w", ErrInvalidRequest)
	}
	return fromOpenAIResponse(&out), nil
}

func (o *OpenAI) buildRequest(req Request) openAIRequest {
	modelName := req.Model
	if modelName == "" {
		modelName = o.cfg.Model
	}
	out := openAIRequest{
		Model:           modelName,
		Temperature:     req.Temperature,
		Stop:            req.Stop,
		ReasoningEffort: OpenAIEffort(req.Effort),
	}
	if req.MaxTokens > 0 {
		out.MaxTokens = req.MaxTokens
	}
	if req.System != "" {
		out.Messages = append(out.Messages, openAIMessage{Role: RoleSystem, Content: req.System})
	}
	for _, t := range req.Tools {
		var tool openAITool
		tool.Type = "function"
		tool.Function.Name = t.Name
		tool.Function.Description = t.Description
		tool.Function.Parameters = t.Parameters
		out.Tools = append(out.Tools, tool)
	}
	for _, m := range req.Messages {
		msg := openAIMessage{
			Role:       m.Role,
			ToolCallID: m.ToolCallID,
			Name:       m.Name,
		}
		if m.Content != "" {
			msg.Content = m.Content
		}
		if msg.Role == "" {
			msg.Role = RoleUser
		}
		for _, tc := range m.ToolCalls {
			var call openAIToolCall
			call.ID = tc.ID
			call.Type = "function"
			call.Function.Name = tc.Name
			call.Function.Arguments = tc.Arguments
			msg.ToolCalls = append(msg.ToolCalls, call)
		}
		out.Messages = append(out.Messages, msg)
	}
	if !req.Cache.Disabled {
		switch openAICacheStyle(o.cfg.PromptCache, o.cfg.BaseURL) {
		case CacheKey:
			out.PromptCacheKey = req.Cache.Key
		case CacheControl:
			markOpenAIBreakpoints(out.Messages, &cacheControl{Type: "ephemeral", TTL: req.Cache.ttlValue()})
		}
	}
	return out
}

func fromOpenAIResponse(in *openAIResponse) *Response {
	choice := in.Choices[0]
	msg := Message{Role: RoleAssistant, Content: choice.Message.Content}
	for _, tc := range choice.Message.ToolCalls {
		msg.ToolCalls = append(msg.ToolCalls, ToolCall{
			ID:        tc.ID,
			Name:      tc.Function.Name,
			Arguments: tc.Function.Arguments,
		})
	}
	stop := choice.FinishReason
	if len(msg.ToolCalls) > 0 {
		stop = "tool_use"
	}
	return &Response{
		Message: msg,
		// OpenAI-compatible APIs report prompt_tokens as the total including
		// cached tokens; normalize so cached tokens are not billed twice.
		Usage: NormalizeUsage(Usage{
			InputTokens:  in.Usage.PromptTokens,
			OutputTokens: in.Usage.CompletionTokens,
			CacheRead:    cachedTokens(in.Usage.PromptTokensDetails.CachedTokens, in.Usage.CacheReadTokens, in.Usage.CacheReadInputTokens),
		}, true),
		StopReason: stop,
		Model:      in.Model,
	}
}

func openAIError(status int, body []byte) error {
	msg := strings.TrimSpace(string(body))
	var parsed openAIResponse
	if json.Unmarshal(body, &parsed) == nil && parsed.Error != nil {
		msg = parsed.Error.Message
	}
	if status == http.StatusTooManyRequests {
		return fmt.Errorf("openai: status %d: %w", status, ErrRateLimited)
	}
	if status == http.StatusBadRequest && isContextOverflow(msg) {
		return fmt.Errorf("openai: status %d: %s: %w", status, truncateForError(msg), ErrContextOverflow)
	}
	if status >= 400 && status < 500 {
		return fmt.Errorf("openai: status %d: %s: %w", status, truncateForError(msg), ErrInvalidRequest)
	}
	return fmt.Errorf("openai: status %d: %s", status, truncateForError(msg))
}

// markOpenAIBreakpoints sets cache_control on the system prompt and the two
// newest messages with text, as on the Anthropic API: the gateway forwards
// them to providers that need explicit breakpoints.
func markOpenAIBreakpoints(msgs []openAIMessage, cc *cacheControl) {
	mark := func(m *openAIMessage) bool {
		text, ok := m.Content.(string)
		if !ok || text == "" {
			return false
		}
		m.Content = []openAIPart{{Type: "text", Text: text, CacheControl: cc}}
		return true
	}
	if len(msgs) > 0 && msgs[0].Role == RoleSystem {
		mark(&msgs[0])
	}
	left := 2
	for i := len(msgs) - 1; i > 0 && left > 0; i-- {
		if msgs[i].Role != RoleSystem && mark(&msgs[i]) {
			left--
		}
	}
}
