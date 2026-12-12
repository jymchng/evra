package client

import (
	"strings"
	"testing"
)

func TestDebugFilterAndLog(t *testing.T) {
	if DebugFilter("") != nil {
		t.Fatal("empty filter should keep all")
	}
	only := DebugFilter("api")
	if !only("api") || only("events") {
		t.Fatal("include filter")
	}
	not := DebugFilter("!events")
	if !not("api") || not("events") {
		t.Fatal("exclude filter")
	}
	var b strings.Builder
	SetDebug(&b, only)
	debugf("api", "GET /x → 200")
	debugf("events", "dropped")
	SetDebug(nil, nil)
	debugf("api", "after stop")
	if got := b.String(); !strings.Contains(got, "[api] GET /x → 200") || strings.Contains(got, "dropped") || strings.Contains(got, "after stop") {
		t.Fatalf("log:\n%s", got)
	}
}
