package client

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

// Debug logging (Claude Code's --debug): every API call and every streamed
// event, one line each, to a writer the CLI opens.
var (
	debugMu     sync.Mutex
	debugOut    io.Writer
	debugFilter func(category string) bool
)

// SetDebug starts debug logging to w for the categories filter accepts
// ("api", "events"); nil filter accepts all. A nil w stops logging.
func SetDebug(w io.Writer, filter func(category string) bool) {
	debugMu.Lock()
	defer debugMu.Unlock()
	debugOut, debugFilter = w, filter
}

func debugf(category, format string, args ...any) {
	debugMu.Lock()
	defer debugMu.Unlock()
	if debugOut == nil || (debugFilter != nil && !debugFilter(category)) {
		return
	}
	line := fmt.Sprintf(format, args...)
	fmt.Fprintf(debugOut, "%s [%s] %s\n", time.Now().Format("15:04:05.000"), category, strings.TrimRight(line, "\n"))
}

// DebugFilter parses Claude Code's --debug filter: "api,events" keeps
// those categories, "!events" drops them; "" keeps all.
func DebugFilter(spec string) func(string) bool {
	spec = strings.TrimSpace(spec)
	if spec == "" || spec == "true" {
		return nil
	}
	include, exclude := map[string]bool{}, map[string]bool{}
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if neg, ok := strings.CutPrefix(part, "!"); ok {
			exclude[neg] = true
		} else if part != "" {
			include[part] = true
		}
	}
	return func(c string) bool {
		if exclude[c] {
			return false
		}
		return len(include) == 0 || include[c]
	}
}
