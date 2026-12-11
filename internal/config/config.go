// Package config loads OnlyBash configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jymchng/onlybash/internal/core"
)

// Config is the complete server configuration.
type Config struct {
	APIAddr   string
	MachineID string
	DataDir   string
	APIToken  string

	Provider string
	Model    string
	APIKey   string
	BaseURL  string

	Transport string
	NATSURL   string
	LeaseTTL  time.Duration

	DBURL string

	Executor      string
	SandboxImage  string
	SandboxNet    bool
	SandboxCPUs   string
	SandboxMemory string

	LogLevel  string
	LogFormat string

	DefaultExecution core.ExecutionConfig
}

// Load reads configuration from the environment, applying defaults.
func Load() (*Config, error) {
	c := &Config{
		APIAddr:          env("ONLYBASH_API_ADDR", ":8080"),
		MachineID:        env("ONLYBASH_MACHINE_ID", defaultMachineID()),
		DataDir:          env("ONLYBASH_DATA_DIR", ".onlybash"),
		APIToken:         os.Getenv("ONLYBASH_API_TOKEN"),
		Provider:         strings.ToLower(env("ONLYBASH_PROVIDER", "anthropic")),
		Model:            env("ONLYBASH_MODEL", "claude-sonnet-5-5"),
		BaseURL:          os.Getenv("ONLYBASH_BASE_URL"),
		Transport:        strings.ToLower(env("ONLYBASH_TRANSPORT", "memory")),
		NATSURL:          env("ONLYBASH_NATS_URL", "nats://127.0.0.1:4222"),
		DBURL:            os.Getenv("ONLYBASH_DB_URL"),
		Executor:         strings.ToLower(env("ONLYBASH_EXECUTOR", "local")),
		SandboxImage:     env("ONLYBASH_SANDBOX_IMAGE", "python:3.12-slim"),
		SandboxCPUs:      env("ONLYBASH_SANDBOX_CPUS", "2"),
		SandboxMemory:    env("ONLYBASH_SANDBOX_MEMORY", "2g"),
		LogLevel:         strings.ToLower(env("ONLYBASH_LOG_LEVEL", "info")),
		LogFormat:        strings.ToLower(env("ONLYBASH_LOG_FORMAT", "json")),
		DefaultExecution: core.DefaultExecutionConfig(),
	}

	ttl, err := time.ParseDuration(env("ONLYBASH_LEASE_TTL", "30s"))
	if err != nil {
		return nil, fmt.Errorf("ONLYBASH_LEASE_TTL: %w", err)
	}
	c.LeaseTTL = ttl

	if c.SandboxNet, err = parseBool(env("ONLYBASH_SANDBOX_NETWORK", "false")); err != nil {
		return nil, fmt.Errorf("ONLYBASH_SANDBOX_NETWORK: %w", err)
	}

	// API key fallbacks by provider.
	if c.APIKey = os.Getenv("ONLYBASH_API_KEY"); c.APIKey == "" {
		switch c.Provider {
		case "anthropic":
			c.APIKey = os.Getenv("ANTHROPIC_API_KEY")
		case "openai":
			c.APIKey = os.Getenv("OPENAI_API_KEY")
		}
	}

	if err := c.Validate(); err != nil {
		return nil, err
	}
	return c, nil
}

// Validate checks enumerations and required combinations.
func (c *Config) Validate() error {
	switch c.Provider {
	case "anthropic", "openai", "fake":
	default:
		return fmt.Errorf("ONLYBASH_PROVIDER %q: want anthropic, openai or fake", c.Provider)
	}
	switch c.Transport {
	case "memory", "nats":
	default:
		return fmt.Errorf("ONLYBASH_TRANSPORT %q: want memory or nats", c.Transport)
	}
	switch c.Executor {
	case "local", "docker", "none":
	default:
		return fmt.Errorf("ONLYBASH_EXECUTOR %q: want local, docker or none", c.Executor)
	}
	if c.APIAddr == "" {
		return errors.New("ONLYBASH_API_ADDR must not be empty")
	}
	if c.LeaseTTL <= 0 {
		return errors.New("ONLYBASH_LEASE_TTL must be positive")
	}
	return nil
}

// Redacted returns a copy safe for logging (no secrets).
func (c Config) Redacted() Config {
	if c.APIKey != "" {
		c.APIKey = "***"
	}
	if c.APIToken != "" {
		c.APIToken = "***"
	}
	if c.DBURL != "" {
		c.DBURL = redactDSN(c.DBURL)
	}
	return c
}

// redactDSN removes credentials from a database URL, keeping the scheme, host
// and database name so the value stays useful for logs.
func redactDSN(dsn string) string {
	// scheme://user:pass@host/db -> scheme://***@host/db
	at := strings.LastIndex(dsn, "@")
	if at < 0 {
		return dsn
	}
	schemeEnd := strings.Index(dsn, "://")
	if schemeEnd < 0 || schemeEnd > at {
		return dsn
	}
	return dsn[:schemeEnd+3] + "***@" + dsn[at+1:]
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func parseBool(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true, nil
	case "0", "false", "no", "off", "":
		return false, nil
	}
	return strconv.ParseBool(s)
}

func defaultMachineID() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "machine-local"
	}
	return h
}
