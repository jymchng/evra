package model

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
)

// Provider definitions (names, base URLs, key variables, default models)
// are data, owned by internal/config (defaults/providers.json plus the
// settings files). This package only speaks the wire protocols.

// Wire is the HTTP API a provider speaks.
type Wire string

const (
	// WireAnthropic is the Anthropic Messages API.
	WireAnthropic Wire = "anthropic"
	// WireOpenAI is the OpenAI Chat Completions API, which most providers and
	// local servers implement.
	WireOpenAI Wire = "openai"
	// WireCodex is the ChatGPT subscription's Responses API, signed in with
	// `onlybash auth login chatgpt`.
	WireCodex Wire = "codex"
	// WireFake is the in-process scripted provider used for tests.
	WireFake Wire = "fake"
)

// ListModels asks the provider for its model ids (GET {base}/models, which
// the OpenAI and Anthropic APIs and most compatible servers implement).
func ListModels(ctx context.Context, cfg ProviderConfig) ([]string, error) {
	wire := cfg.wire()
	if wire == WireCodex {
		return codexModels(ctx, cfg)
	}
	var url string
	switch wire {
	case WireAnthropic:
		url = cfg.anthropicURL("models?limit=100")
	case WireOpenAI:
		url = cfg.openaiURL("models")
	default:
		return nil, fmt.Errorf("provider %q does not list models", cfg.Name)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if wire == WireAnthropic {
		cfg.setAuth(req, "x-api-key", false)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else {
		cfg.setAuth(req, "Authorization", true)
	}
	resp, err := clientOr(cfg.HTTPClient).Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	var body struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []struct { // Gemini native shape, for completeness
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&body); err != nil {
		return nil, fmt.Errorf("%s: %w", url, err)
	}
	var ids []string
	for _, d := range body.Data {
		if d.ID != "" {
			ids = append(ids, d.ID)
		}
	}
	for _, m := range body.Models {
		if m.Name != "" {
			ids = append(ids, strings.TrimPrefix(m.Name, "models/"))
		}
	}
	sort.Strings(ids)
	return ids, nil
}
