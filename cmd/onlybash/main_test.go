package main

import (
	"os"
	"testing"
)

// TestMain points ONLYBASH_HOME at an empty directory so the developer's
// ~/.onlybash/settings.json never leaks into tests.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "onlybash-home-")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("ONLYBASH_HOME", dir)
	// Never start a per-user daemon from tests.
	if os.Getenv("ONLYBASH_SERVER") == "" {
		_ = os.Setenv("ONLYBASH_SERVER", "http://127.0.0.1:1")
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
