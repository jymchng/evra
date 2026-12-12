package main

import (
	"strings"
	"testing"
)

func TestTailLinesStartsAtWholeLine(t *testing.T) {
	short := "a\nb\n"
	if got := tailLines([]byte(short)); got != short {
		t.Fatalf("short input changed: %q", got)
	}
	long := strings.Repeat("0123456789\n", 3000) // 33,000 bytes
	got := tailLines([]byte(long))
	if len(got) > 16<<10 || !strings.HasPrefix(got, "0123456789\n") || !strings.HasSuffix(got, "0123456789\n") {
		t.Fatalf("tail of %d bytes starts %q", len(got), got[:12])
	}
}

func TestLogsRejectsTwoSelectors(t *testing.T) {
	var out, errb strings.Builder
	if code := runLogs([]string{"a", "b"}, &out, &errb); code != exitUsage {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
}
