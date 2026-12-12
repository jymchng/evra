package runtime

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jymchng/onlybash/internal/core"
	"github.com/jymchng/onlybash/internal/memory"
)

func TestAutoMemoryInPlanMode(t *testing.T) {
	t.Parallel()
	notes := &memory.Notes{Dir: t.TempDir()}
	const text = "durable note"
	if _, err := notes.Save(t.Context(), memory.Version(""), text); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{
		AutoMemory: notes,
		Execution:  core.ExecutionConfig{PermissionMode: core.PermPlan},
		Rules:      &PermissionRules{Allow: []string{"auto_memory"}},
	}
	tool := NewEngine(Options{}).autoMemoryTool(cfg)
	read := tool.exec(t.Context(), json.RawMessage("{}"))
	if read.IsError || read.Data["content"] != text || read.Data["version"] != memory.Version(text) {
		t.Fatalf("plan read: %+v", read)
	}
	args, err := json.Marshal(map[string]string{"version": memory.Version(text), "content": "changed"})
	if err != nil {
		t.Fatal(err)
	}
	write := tool.exec(t.Context(), args)
	if !write.IsError || !strings.Contains(write.encode(), "read-only") {
		t.Fatalf("plan write: %+v", write)
	}
	got, _, err := notes.Read()
	if err != nil || got != text {
		t.Fatalf("notes changed in plan mode: %q, %v", got, err)
	}
}
