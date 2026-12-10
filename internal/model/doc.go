// Package model defines the model-provider abstraction used by the Freehand
// runtime.
//
// Providers are interchangeable: the same Request/Response shape covers the
// Anthropic Messages API, any OpenAI-compatible chat-completions endpoint, and a
// deterministic scripted fake used in tests.
package model
