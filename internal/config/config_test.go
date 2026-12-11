package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	// Clear everything this test depends on.
	for _, k := range []string{
		"ONLYBASH_API_ADDR", "ONLYBASH_MACHINE_ID", "ONLYBASH_DATA_DIR", "ONLYBASH_API_TOKEN",
		"ONLYBASH_PROVIDER", "ONLYBASH_MODEL", "ONLYBASH_API_KEY", "ONLYBASH_BASE_URL",
		"ONLYBASH_TRANSPORT", "ONLYBASH_NATS_URL", "ONLYBASH_DB_URL", "ONLYBASH_EXECUTOR",
		"ONLYBASH_LEASE_TTL", "ONLYBASH_SANDBOX_NETWORK", "ANTHROPIC_API_KEY", "OPENAI_API_KEY",
	} {
		t.Setenv(k, "")
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.APIAddr != ":8080" {
		t.Fatalf("APIAddr = %q", cfg.APIAddr)
	}
	if cfg.Provider != "anthropic" {
		t.Fatalf("Provider = %q", cfg.Provider)
	}
	if cfg.Transport != "memory" {
		t.Fatalf("Transport = %q", cfg.Transport)
	}
	if cfg.Executor != "local" {
		t.Fatalf("Executor = %q", cfg.Executor)
	}
	if cfg.LeaseTTL != 30*time.Second {
		t.Fatalf("LeaseTTL = %v", cfg.LeaseTTL)
	}
	if cfg.SandboxNet {
		t.Fatal("SandboxNet should default to false")
	}
	if cfg.MachineID == "" {
		t.Fatal("MachineID must not be empty")
	}
	if cfg.DefaultExecution.MaxBudgetUSD <= 0 {
		t.Fatalf("default budget: %+v", cfg.DefaultExecution)
	}
}

func TestAPIKeyFallback(t *testing.T) {
	t.Setenv("ONLYBASH_PROVIDER", "anthropic")
	t.Setenv("ONLYBASH_API_KEY", "")
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-test")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.APIKey != "sk-ant-test" {
		t.Fatalf("APIKey = %q", cfg.APIKey)
	}

	t.Setenv("ONLYBASH_PROVIDER", "openai")
	t.Setenv("OPENAI_API_KEY", "sk-openai")
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.APIKey != "sk-openai" {
		t.Fatalf("APIKey = %q", cfg.APIKey)
	}
}

func TestValidateRejectsUnknownEnums(t *testing.T) {
	cases := map[string]func(*Config){
		"provider":  func(c *Config) { c.Provider = "gopher" },
		"transport": func(c *Config) { c.Transport = "carrier-pigeon" },
		"executor":  func(c *Config) { c.Executor = "magic" },
		"addr":      func(c *Config) { c.APIAddr = "" },
		"lease":     func(c *Config) { c.LeaseTTL = 0 },
	}
	for name, mutate := range cases {
		c := &Config{Provider: "anthropic", Transport: "memory", Executor: "local", APIAddr: ":0", LeaseTTL: time.Second}
		mutate(c)
		if err := c.Validate(); err == nil {
			t.Fatalf("%s: expected validation error", name)
		}
	}
}

func TestValidateAcceptsKnownEnums(t *testing.T) {
	c := &Config{Provider: "fake", Transport: "nats", Executor: "docker", APIAddr: ":0", LeaseTTL: time.Second}
	if err := c.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBadLeaseTTL(t *testing.T) {
	t.Setenv("ONLYBASH_LEASE_TTL", "not-a-duration")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "ONLYBASH_LEASE_TTL") {
		t.Fatalf("want lease error, got %v", err)
	}
}

func TestBadSandboxNetwork(t *testing.T) {
	t.Setenv("ONLYBASH_SANDBOX_NETWORK", "sometimes")
	if _, err := Load(); err == nil {
		t.Fatal("want error for invalid boolean")
	}
}

func TestSandboxNetworkParsing(t *testing.T) {
	for _, v := range []string{"1", "true", "yes", "on"} {
		t.Setenv("ONLYBASH_SANDBOX_NETWORK", v)
		cfg, err := Load()
		if err != nil {
			t.Fatalf("%q: %v", v, err)
		}
		if !cfg.SandboxNet {
			t.Fatalf("%q: expected true", v)
		}
	}
	for _, v := range []string{"0", "false", "no", "off", ""} {
		t.Setenv("ONLYBASH_SANDBOX_NETWORK", v)
		cfg, err := Load()
		if err != nil {
			t.Fatalf("%q: %v", v, err)
		}
		if cfg.SandboxNet {
			t.Fatalf("%q: expected false", v)
		}
	}
}

func TestRedactedHidesSecrets(t *testing.T) {
	c := Config{
		APIKey:   "sk-secret",
		APIToken: "tok-secret",
		DBURL:    "postgres://user:pass@host:5432/db",
	}
	r := c.Redacted()
	if r.APIKey != "***" || r.APIToken != "***" {
		t.Fatalf("secrets not redacted: %+v", r)
	}
	if strings.Contains(r.DBURL, "pass") {
		t.Fatalf("dsn password leaked: %s", r.DBURL)
	}
	// The original must be untouched.
	if c.APIKey != "sk-secret" {
		t.Fatal("Redacted mutated the receiver")
	}
}
