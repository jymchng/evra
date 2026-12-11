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
	if strings.TrimSpace(cfg.Model) == "" {
		cfg.Model = "gpt-5"
	}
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
}

type openAIMessage struct {
	Role       string           `json:"role"`
	Content    string           `json:"content,omitempty"`
	ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
	Name       string           `json:"name,omitempty"`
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
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("openai: encode request: %w", err)
	}
	url := endpointURL(baseURLOr(o.cfg.BaseURL, "https://api.openai.com"), "v1", "chat/completions")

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
		if o.cfg.APIKey != "" {
			httpReq.Header.Set("Authorization", "Bearer "+o.cfg.APIKey)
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
		Model:       modelName,
		Temperature: req.Temperature,
		Stop:        req.Stop,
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
			Content:    m.Content,
			ToolCallID: m.ToolCallID,
			Name:       m.Name,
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
