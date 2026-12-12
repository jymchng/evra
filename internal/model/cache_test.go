package model

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func conversation() []Message {
	return []Message{
		{Role: RoleUser, Content: "list files"},
		{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "c0", Name: "bash", Arguments: `{"command":"ls"}`}}},
		{Role: RoleTool, ToolCallID: "c0", Content: "a.txt"},
		{Role: RoleUser, Content: "and now?"},
	}
}

func TestAnthropicStreamAndBreakpoints(t *testing.T) {
	t.Parallel()
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		w.Header().Set("Content-Type", "text/event-stream")
		for _, ev := range []string{
			`{"type":"message_start","message":{"id":"m1","model":"claude-x","role":"assistant","usage":{"input_tokens":10,"cache_read_input_tokens":900,"cache_creation_input_tokens":50,"output_tokens":1}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hel"}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"lo"}}`,
			`{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"t1","name":"bash","input":{}}}`,
			`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"command\":"}}`,
			`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"\"pwd\"}"}}`,
			`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":42}}`,
			`{"type":"message_stop"}`,
		} {
			io.WriteString(w, "event: x\ndata: "+ev+"\n\n")
		}
	}))
	defer srv.Close()
	p, _ := NewAnthropic(ProviderConfig{APIKey: "k", BaseURL: srv.URL, Model: "claude-x"})
	resp, err := p.Complete(context.Background(), Request{
		System: "sys", Messages: conversation(), MaxTokens: 128000,
		Tools: []ToolSchema{{Name: "bash"}}, Cache: PromptCache{Key: "ses_1", TTL: "1h"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Message.Content != "Hello" || len(resp.Message.ToolCalls) != 1 || resp.Message.ToolCalls[0].Arguments != `{"command":"pwd"}` {
		t.Fatalf("message %+v", resp.Message)
	}
	if u := resp.Usage; u.OutputTokens != 42 || u.CacheRead != 900 || u.CacheWrite != 50 || u.InputTokens != 10 {
		t.Fatalf("usage %+v", u)
	}
	if got["stream"] != true || got["max_tokens"] != float64(128000) {
		t.Fatalf("stream/max_tokens: %v %v", got["stream"], got["max_tokens"])
	}
	raw, _ := json.Marshal(got)
	if n := strings.Count(string(raw), `"cache_control"`); n != 4 {
		t.Fatalf("want 4 breakpoints, got %d: %s", n, raw)
	}
	if !strings.Contains(string(raw), `"ttl":"1h"`) {
		t.Fatal("ttl not sent")
	}
	// The newest message carries a breakpoint.
	msgs := got["messages"].([]any)
	last := msgs[len(msgs)-1].(map[string]any)["content"].([]any)
	if last[len(last)-1].(map[string]any)["cache_control"] == nil {
		t.Fatal("last message has no breakpoint")
	}
}

func TestAnthropicCachingOff(t *testing.T) {
	t.Parallel()
	a := &Anthropic{cfg: ProviderConfig{}}
	raw, _ := json.Marshal(a.buildRequest(Request{System: "s", Messages: conversation(), Tools: []ToolSchema{{Name: "x"}}, Cache: PromptCache{Disabled: true}}))
	if strings.Contains(string(raw), "cache_control") {
		t.Fatalf("caching off but breakpoints sent: %s", raw)
	}
}

func TestOpenAICacheStyles(t *testing.T) {
	t.Parallel()
	req := Request{System: "s", Messages: conversation(), Cache: PromptCache{Key: "ses_1"}}

	o := &OpenAI{cfg: ProviderConfig{BaseURL: "https://api.openai.com/v1"}}
	raw, _ := json.Marshal(o.buildRequest(req))
	if !strings.Contains(string(raw), `"prompt_cache_key":"ses_1"`) || strings.Contains(string(raw), "cache_control") {
		t.Fatalf("openai: %s", raw)
	}

	o = &OpenAI{cfg: ProviderConfig{BaseURL: "https://openrouter.ai/api/v1"}}
	raw, _ = json.Marshal(o.buildRequest(req))
	if n := strings.Count(string(raw), "cache_control"); n != 3 || strings.Contains(string(raw), "prompt_cache_key") {
		t.Fatalf("openrouter: %d breakpoints: %s", n, raw)
	}

	o = &OpenAI{cfg: ProviderConfig{BaseURL: "https://api.deepseek.com/v1"}}
	raw, _ = json.Marshal(o.buildRequest(req))
	if strings.Contains(string(raw), "cache_control") || strings.Contains(string(raw), "prompt_cache_key") {
		t.Fatalf("automatic caching needs no hints: %s", raw)
	}

	o = &OpenAI{cfg: ProviderConfig{BaseURL: "https://gw.example/v1", PromptCache: CacheKey}}
	raw, _ = json.Marshal(o.buildRequest(req))
	if !strings.Contains(string(raw), `"prompt_cache_key":"ses_1"`) {
		t.Fatalf("explicit style ignored: %s", raw)
	}
}

func TestOutputCapFromError(t *testing.T) {
	t.Parallel()
	cases := map[string]int{
		"anthropic: status 400: max_tokens: 128000 > 64000, which is the maximum allowed number of output tokens for claude-x": 64000,
		"openai: max_tokens is too large: 128000. This model supports at most 16384 completion tokens":                         16384,
		"groq: `max_completion_tokens` must be less than or equal to `32,768`, the maximum value for this model":               32768,
	}
	for msg, want := range cases {
		if n, ok := OutputCapFromError(errors.New(msg), 128000); !ok || n != want {
			t.Errorf("%q: got %d %v, want %d", msg, n, ok, want)
		}
	}
	if _, ok := OutputCapFromError(errors.New("rate limited: retry in 30s"), 128000); ok {
		t.Error("unrelated error parsed as a cap")
	}
}

func TestParseCacheStyle(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]CacheStyle{"": CacheAuto, "auto": CacheAuto, "KEY": CacheKey, "cache_control": CacheControl, "none": CacheOff} {
		if got, err := ParseCacheStyle(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	if _, err := ParseCacheStyle("bogus"); err == nil {
		t.Error("bogus accepted")
	}
}

func TestEffortInRequests(t *testing.T) {
	t.Parallel()
	a := &Anthropic{cfg: ProviderConfig{}}
	raw, _ := json.Marshal(a.buildRequest(Request{Messages: conversation(), Effort: "xhigh"}))
	if !strings.Contains(string(raw), `"output_config":{"effort":"xhigh"}`) {
		t.Fatalf("anthropic: %s", raw)
	}
	raw, _ = json.Marshal(a.buildRequest(Request{Messages: conversation()}))
	if strings.Contains(string(raw), "output_config") {
		t.Fatalf("anthropic without effort: %s", raw)
	}
	o := &OpenAI{cfg: ProviderConfig{}}
	raw, _ = json.Marshal(o.buildRequest(Request{Messages: conversation(), Effort: "max"}))
	if !strings.Contains(string(raw), `"reasoning_effort":"high"`) {
		t.Fatalf("openai: %s", raw)
	}
	raw, _ = json.Marshal(o.buildRequest(Request{Messages: conversation(), Effort: "low"}))
	if !strings.Contains(string(raw), `"reasoning_effort":"low"`) {
		t.Fatalf("openai low: %s", raw)
	}
}
