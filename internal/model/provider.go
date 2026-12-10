package model

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

// ProviderConfig selects and configures a model provider. BaseURL overrides the
// provider default and is useful for gateways and OpenAI-compatible servers;
// HTTPClient overrides the default client for tests and custom transports.
type ProviderConfig struct {
	Name       string
	Model      string
	APIKey     string
	BaseURL    string
	HTTPClient *http.Client
}

// NewFromConfig constructs the provider selected by cfg.Name. Recognised names
// are "anthropic" (also "claude"), "openai" (also "openai-compatible" and
// "compatible"), and "fake". Names are matched case-insensitively.
func NewFromConfig(cfg ProviderConfig) (Provider, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.Name)) {
	case "anthropic", "claude":
		return NewAnthropic(cfg)
	case "openai", "openai-compatible", "openai_compatible", "compatible":
		return NewOpenAI(cfg)
	case "fake":
		return NewFake(nil), nil
	case "":
		return nil, fmt.Errorf("model: provider name is required")
	default:
		return nil, fmt.Errorf("model: unknown provider %q (want anthropic, openai or fake)", cfg.Name)
	}
}

// DefaultRequestTimeout bounds a single completion request. Without it a stalled
// provider would silently consume the whole run budget; a model turn should
// either finish or fail in minutes, not hang.
const DefaultRequestTimeout = 5 * time.Minute

// defaultHTTPClient is used when the caller supplies none. It has a bounded
// timeout so a hung provider fails the turn instead of blocking until the run
// deadline.
var defaultHTTPClient = &http.Client{Timeout: DefaultRequestTimeout}

// clientOr returns cfg.Client or a bounded default HTTP client.
func clientOr(c *http.Client) *http.Client {
	if c != nil {
		return c
	}
	return defaultHTTPClient
}

// baseURLOr returns cfg.BaseURL without a trailing slash, or def.
func baseURLOr(cfg, def string) string {
	u := strings.TrimSpace(cfg)
	if u == "" {
		u = def
	}
	return strings.TrimRight(u, "/")
}

// endpointURL joins a base URL and a provider path, tolerating bases that
// already end in the API version prefix.
func endpointURL(base, version, path string) string {
	if strings.HasSuffix(base, "/"+version) {
		return base + "/" + path
	}
	return base + "/" + version + "/" + path
}

// retryPolicy caps retries and controls the backoff used for 429/5xx responses.
type retryPolicy struct {
	attempts int           // total attempts, including the first
	backoff  func(int) int // milliseconds before retry n (1-based)
}

// defaultRetry attempts each request three times, backing off exponentially.
var defaultRetry = retryPolicy{
	attempts: 3,
	backoff:  func(n int) int { return 100 * (1 << (n - 1)) },
}

// isRetryableStatus reports whether an HTTP status warrants a retry.
func isRetryableStatus(code int) bool {
	return code == http.StatusTooManyRequests || code >= 500
}

// isContextOverflow reports whether a 400-class error body describes an
// over-long prompt.
func isContextOverflow(body string) bool {
	b := strings.ToLower(body)
	if !strings.Contains(b, "context") && !strings.Contains(b, "prompt") &&
		!strings.Contains(b, "tokens") {
		return false
	}
	for _, hint := range []string{"length", "too long", "too many", "maximum", "exceed", "limit"} {
		if strings.Contains(b, hint) {
			return true
		}
	}
	return false
}
