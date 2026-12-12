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

func TestOutputFormatFlags(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
		msg  string
	}{
		{[]string{"-p", "--output-format", "yaml", "hi"}, exitUsage, "must be text, json or stream-json"},
		{[]string{"--output-format", "json", "--bg", "hi"}, exitUsage, "only works with --print"},
		{[]string{"-p", "--output-format", "stream-json", "hi"}, exitError, "requires --verbose"},
	} {
		var out, errb strings.Builder
		if code := launchChat("chat", tc.args, &out, &errb); code != tc.code || !strings.Contains(errb.String(), tc.msg) {
			t.Errorf("%v: code %d, stderr %q", tc.args, code, errb.String())
		}
	}
}

func TestSplitToolRules(t *testing.T) {
	got := splitToolRules("Bash(git log *), Edit  WebFetch(domain:x.com),Read")
	want := []string{"Bash(git log *)", "Edit", "WebFetch(domain:x.com)", "Read"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
}

func TestInputFormatFlags(t *testing.T) {
	var out, errb strings.Builder
	if code := launchChat("chat", []string{"-p", "--input-format", "stream-json", "x"}, &out, &errb); code != exitError || !strings.Contains(errb.String(), "requires output-format=stream-json") {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	errb.Reset()
	if code := launchChat("chat", []string{"-p", "--input-format", "xml", "x"}, &out, &errb); code != exitUsage {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
}
