package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

func TestDoctorReportsBrokenSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ONLYBASH_HOME", home)
	t.Setenv("ONLYBASH_PROVIDER", "")
	if err := os.WriteFile(filepath.Join(home, "settings.json"), []byte(`{"provider":`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errb strings.Builder
	if code := runDoctor(nil, &out, &errb); code != exitError {
		t.Fatalf("exit %d", code)
	}
	if got := out.String(); !strings.Contains(got, "settings.json: invalid") || strings.Count(got, "unexpected end of JSON input") != 2 {
		t.Fatalf("output:\n%s", got)
	}
}

func TestRmRefusesWorkingAndRemovesFinished(t *testing.T) {
	t.Parallel()
	var state, patched = "RUNNING", ""
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/sessions", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"sessions":[{"session_id":"ses_9","agent_id":"agt_1","status":"running","background":true,"title":"study"}]}`))
	})
	mux.HandleFunc("/v1/tasks", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		_, _ = w.Write([]byte(`{"tasks":[{"task_id":"tsk_9","session_id":"ses_9","agent_id":"agt_1","state":"` + state + `"}]}`))
	})
	mux.HandleFunc("/v1/sessions/ses_9", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		patched = r.Method + " " + string(b)
		mu.Unlock()
		_, _ = w.Write([]byte(`{}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	code, _, errOut := run("rm", "ses_9", "--server", srv.URL)
	if code != exitError || !strings.Contains(errOut, "still working") {
		t.Fatalf("working: code %d err %q", code, errOut)
	}
	mu.Lock()
	state = "COMPLETED"
	mu.Unlock()
	code, out, errOut := run("rm", "ses_9", "--server", srv.URL)
	if code != exitOK || !strings.Contains(out, "Removed ses_9") || !strings.Contains(patched, `"background":false`) {
		t.Fatalf("finished: code %d out %q err %q patched %q", code, out, errOut, patched)
	}
}
