package server

import (
	"errors"
	"strings"
	"testing"
)

// A task on a provider that could not be built says why, not only that
// there is none.
func TestNoProviderNamesCause(t *testing.T) {
	t.Parallel()
	s := &Server{providerErr: errors.New("anthropic: api key is required")}
	if _, err := s.providerFor(""); err == nil || !strings.Contains(err.Error(), "anthropic: api key is required") || !strings.Contains(err.Error(), "onlybash doctor") {
		t.Fatalf("err = %v", err)
	}
	if err := (&Server{}).noProvider(); err.Error() != "no model provider configured" {
		t.Fatalf("no cause: %v", err)
	}
}

// An agent's provider other than the active one that cannot be built names
// the provider and how to save it.
func TestOtherProviderHint(t *testing.T) {
	h := otherProviderHint("anthropic")
	for _, want := range []string{`provider "anthropic"`, "onlybash config add-provider anthropic", "onlybash config check"} {
		if !strings.Contains(h, want) {
			t.Fatalf("hint %q lacks %q", h, want)
		}
	}
}
