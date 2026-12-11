package server

import (
	"strings"
	"testing"
)

func TestAllowedModels(t *testing.T) {
	t.Parallel()
	got := allowedModels([]string{"gpt-*", "exact-one"}, []string{"gpt-a", "exact-one", "exact-one-b", "other"})
	if strings.Join(got, ",") != "gpt-a,exact-one" {
		t.Fatalf("got %v", got)
	}
	if got := allowedModels(nil, []string{"a"}); len(got) != 1 {
		t.Fatalf("no allow list filtered: %v", got)
	}
}
