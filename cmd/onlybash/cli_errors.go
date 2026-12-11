package main

import (
	"fmt"

	"github.com/jymchng/onlybash/internal/config"
)

// errNoCredentials explains how to make the active provider usable.
func errNoCredentials(cfg *config.Config) error {
	return fmt.Errorf(`provider %q is not ready (no API key or sign-in).

Pick one:
  onlybash auth login chatgpt                  # your ChatGPT subscription (OAuth)
  onlybash auth login anthropic                # store an API key (or export ANTHROPIC_API_KEY)
  onlybash config set provider ollama          # a local server, no key
  onlybash config set providers.gw.api openai  # any OpenAI-compatible gateway:
  onlybash config set providers.gw.baseUrl http://localhost:4000/v1
  onlybash config set provider gw

See every provider and what it needs: onlybash config providers   (settings: %s)
Or use a server elsewhere: onlybash chat --server http://host:8080`,
		cfg.Provider, config.SettingsPath())
}
