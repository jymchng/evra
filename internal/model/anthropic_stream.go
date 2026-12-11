package model

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// streamIdleTimeout ends a stream that has sent nothing for this long. A
// whole-request timeout would cut off long replies that are still arriving.
const streamIdleTimeout = DefaultRequestTimeout

// streamHTTPClient has no overall timeout: it bounds the wait for response
// headers, and readers bound the gaps between events.
var streamHTTPClient = func() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.ResponseHeaderTimeout = DefaultRequestTimeout
	tr.DialContext = (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	return &http.Client{Transport: tr}
}()

// streamClientOr returns c, or the streaming default.
func streamClientOr(c *http.Client) *http.Client {
	if c != nil {
		return c
	}
	return streamHTTPClient
}

// anthropicStreamEvent is the union of the Messages API's SSE payloads.
type anthropicStreamEvent struct {
	Type         string             `json:"type"`
	Index        int                `json:"index"`
	Message      *anthropicResponse `json:"message"`
	ContentBlock *anthropicPart     `json:"content_block"`
	Delta        struct {
		Type        string `json:"type"`
		Text        string `json:"text"`
		PartialJSON string `json:"partial_json"`
		StopReason  string `json:"stop_reason"`
	} `json:"delta"`
	Usage *struct {
		InputTokens        int64 `json:"input_tokens"`
		OutputTokens       int64 `json:"output_tokens"`
		CacheReadTokens    int64 `json:"cache_read_input_tokens"`
		CacheCreationToken int64 `json:"cache_creation_input_tokens"`
	} `json:"usage"`
	Error *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}

// readAnthropicStream folds a Messages API event stream into the response
// the non-streaming endpoint would have returned.
func readAnthropicStream(ctx context.Context, body io.ReadCloser) (*anthropicResponse, error) {
	idle := time.AfterFunc(streamIdleTimeout, func() { _ = body.Close() })
	defer idle.Stop()

	out := &anthropicResponse{}
	var blocks []anthropicPart
	var inputs []strings.Builder
	sc := bufio.NewScanner(body)
	sc.Buffer(make([]byte, 0, 64<<10), 16<<20)
	done := false
	for sc.Scan() {
		idle.Reset(streamIdleTimeout)
		line := sc.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		var ev anthropicStreamEvent
		if err := json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &ev); err != nil {
			continue
		}
		switch ev.Type {
		case "message_start":
			if ev.Message != nil {
				out.ID, out.Model, out.Role, out.Usage = ev.Message.ID, ev.Message.Model, ev.Message.Role, ev.Message.Usage
			}
		case "content_block_start":
			for len(blocks) <= ev.Index {
				blocks = append(blocks, anthropicPart{})
				inputs = append(inputs, strings.Builder{})
			}
			if ev.ContentBlock != nil {
				blocks[ev.Index] = *ev.ContentBlock
			}
		case "content_block_delta":
			if ev.Index >= len(blocks) {
				continue
			}
			switch ev.Delta.Type {
			case "text_delta":
				blocks[ev.Index].Text += ev.Delta.Text
			case "input_json_delta":
				inputs[ev.Index].WriteString(ev.Delta.PartialJSON)
			}
		case "message_delta":
			if ev.Delta.StopReason != "" {
				out.StopReason = ev.Delta.StopReason
			}
			if u := ev.Usage; u != nil {
				out.Usage.OutputTokens = u.OutputTokens
				if u.InputTokens > 0 {
					out.Usage.InputTokens = u.InputTokens
				}
				if u.CacheReadTokens > 0 {
					out.Usage.CacheReadTokens = u.CacheReadTokens
				}
				if u.CacheCreationToken > 0 {
					out.Usage.CacheCreationToken = u.CacheCreationToken
				}
			}
		case "message_stop":
			done = true
		case "error":
			msg := "stream error"
			if ev.Error != nil {
				msg = ev.Error.Type + ": " + ev.Error.Message
				if ev.Error.Type == "overloaded_error" || ev.Error.Type == "rate_limit_error" {
					return nil, fmt.Errorf("anthropic: %s: %w", msg, ErrRateLimited)
				}
			}
			return nil, fmt.Errorf("anthropic: %s", msg)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := sc.Err(); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("anthropic: read stream: %w", err)
	}
	if !done {
		return nil, errors.New("anthropic: stream ended early (no data for too long or connection closed)")
	}
	for i := range blocks {
		if blocks[i].Type == "tool_use" {
			if s := inputs[i].String(); s != "" && json.Valid([]byte(s)) {
				blocks[i].Input = json.RawMessage(s)
			} else if len(blocks[i].Input) == 0 || string(blocks[i].Input) == "{}" {
				blocks[i].Input = json.RawMessage(`{}`)
			}
		}
	}
	out.Content = blocks
	return out, nil
}
