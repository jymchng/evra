package runtime

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jymchng/evra/internal/core"
	"github.com/jymchng/evra/internal/model"
)

// PromptContext is the environment description handed to BuildSystemPrompt.
// It is a snapshot for one model turn, so the prompt reports the budget that
// remains at that moment.
type PromptContext struct {
	// Mode selects how much environment detail is included. It does not
	// select a procedure; the model chooses its own strategy in every mode.
	Mode core.AutonomyMode
	// WorkspaceRoot is the absolute workspace the model operates in.
	WorkspaceRoot string
	// SessionID identifies the session.
	SessionID string
	// TranscriptPath is the editable working-memory file.
	TranscriptPath string
	// ArtifactDir is where artifact:// references resolve.
	ArtifactDir string
	// Executor names the isolation backend ("local", "docker", "none").
	Executor string
	// Tools is the set of tools currently registered.
	Tools []model.ToolSchema
	// DefaultTimeout applies when a bash call omits timeout_seconds.
	DefaultTimeout time.Duration
	// MaxToolOutput caps a single tool result in bytes.
	MaxToolOutput int
	// ApprovalPolicy is "never", "sensitive" or "always".
	ApprovalPolicy string
	// Budget snapshots the run's resources.
	Budget core.Resources
}

// BuildSystemPrompt renders a short system prompt. It states the environment,
// the available tools, the editable memory and the remaining budget. It never
// contains a workflow: no numbered plan, no "first do X" and no prescribed
// order of operations. Modes only change how much of the environment is
// explained.
func BuildSystemPrompt(p PromptContext) string {
	mode := p.Mode
	if !mode.Valid() {
		mode = core.ModeAdaptive
	}
	var b strings.Builder

	b.WriteString("You are an EVRA agent running on the Freehand runtime. EVRA is autonomous agent infrastructure: it provides a workspace, tools, an editable transcript and enforced budgets, and leaves strategy entirely to you. You decide what to investigate, which tools to use, what to write, and when the task is complete.\n\n")

	b.WriteString("## Environment\n")
	fmt.Fprintf(&b, "Workspace root: %s\n", p.WorkspaceRoot)
	b.WriteString("Every path passed to a tool is relative to this root; absolute paths outside it are rejected.\n")
	if p.SessionID != "" {
		fmt.Fprintf(&b, "Session: %s\n", p.SessionID)
	}
	if p.Executor != "" {
		fmt.Fprintf(&b, "Shell executor: %s\n", p.Executor)
	}
	if p.MaxToolOutput > 0 {
		fmt.Fprintf(&b, "A single tool result is capped at %d bytes; redirect large output to a file and read it in pieces.\n", p.MaxToolOutput)
	}

	switch mode {
	case core.ModeGuided:
		b.WriteString("\nDirectories inside the workspace root:\n")
		fmt.Fprintf(&b, "- %s — scratch space for code, inputs and generated files.\n", p.WorkspaceRoot)
		if p.ArtifactDir != "" {
			fmt.Fprintf(&b, "- %s — durable artifacts, referenced as artifact://<session>/<name>.\n", p.ArtifactDir)
		}
		if p.TranscriptPath != "" {
			fmt.Fprintf(&b, "- %s — your editable working memory.\n", p.TranscriptPath)
		}
		b.WriteString("Shell commands run through the configured executor with the workspace as working directory. Interactive or long-lived processes can be started in the background. There is no fixed pipeline to follow; the mode only gives you more context.\n")
	case core.ModeAdaptive:
		if p.ArtifactDir != "" {
			fmt.Fprintf(&b, "Artifacts are written under %s and referenced as artifact://<session>/<name>.\n", p.ArtifactDir)
		}
		b.WriteString("Commands run in the workspace through the configured executor; background execution is available when you need it.\n")
	case core.ModeAutonomous:
		b.WriteString("You control execution order, working-memory management and delegation within the enforced limits.\n")
	}

	b.WriteString("\n## Tools\n")
	b.WriteString("You choose your own strategy and may write and run scripts. These are the tools currently registered:\n")
	if len(p.Tools) == 0 {
		b.WriteString("- (none)\n")
	} else {
		writeToolDocs(&b, p.Tools)
	}
	if p.DefaultTimeout > 0 {
		fmt.Fprintf(&b, "Each bash call accepts an optional timeout_seconds and may run in the background; when no timeout is given, %s applies.\n", formatSeconds(p.DefaultTimeout))
	} else {
		b.WriteString("Each bash call accepts an optional timeout_seconds and may run in the background.\n")
	}

	b.WriteString("\n## Working memory\n")
	if p.TranscriptPath != "" {
		fmt.Fprintf(&b, "%s is editable working memory, not operational state. You may append to it, replace it, or prune and summarise entries that no longer matter; the infrastructure checkpoints state independently.\n", p.TranscriptPath)
	} else {
		b.WriteString("The transcript is editable working memory. You may prune or summarise it; the infrastructure checkpoints state independently.\n")
	}

	b.WriteString("\n## Budget\n")
	writeBudget(&b, p.Budget, p.ApprovalPolicy)

	b.WriteString("\n## Finishing\n")
	b.WriteString("A turn with no tool calls ends the run: its text is the final answer. In guided mode you may also call the finish tool with your answer. If you run out of budget, turns or wall time the run stops where it is, so keep the transcript and workspace able to reconstruct your progress.\n")

	return b.String()
}

func writeToolDocs(b *strings.Builder, tools []model.ToolSchema) {
	for _, t := range tools {
		desc := strings.TrimSpace(t.Description)
		if desc == "" {
			desc = "No description provided."
		}
		fmt.Fprintf(b, "- %s — %s\n", t.Name, desc)
		props, required := schemaProperties(t.Parameters)
		if len(props) == 0 {
			continue
		}
		for _, name := range sortedKeys(props) {
			kind, detail := describeProperty(props[name])
			req := ""
			if required[name] {
				req = ", required"
			}
			if detail == "" {
				fmt.Fprintf(b, "  - %s (%s%s)\n", name, kind, req)
			} else {
				fmt.Fprintf(b, "  - %s (%s%s): %s\n", name, kind, req, detail)
			}
		}
	}
}

func schemaProperties(params map[string]any) (map[string]any, map[string]bool) {
	required := map[string]bool{}
	if params == nil {
		return nil, required
	}
	if raw, ok := params["required"].([]any); ok {
		for _, r := range raw {
			if s, ok := r.(string); ok {
				required[s] = true
			}
		}
	} else if raw, ok := params["required"].([]string); ok {
		for _, s := range raw {
			required[s] = true
		}
	}
	props := map[string]any{}
	switch v := params["properties"].(type) {
	case map[string]any:
		props = v
	case map[string]map[string]any:
		for k, p := range v {
			props[k] = p
		}
	}
	return props, required
}

func describeProperty(raw any) (kind, detail string) {
	m, ok := raw.(map[string]any)
	if !ok {
		return "value", ""
	}
	if k, ok := m["type"].(string); ok {
		kind = k
	}
	if d, ok := m["description"].(string); ok {
		detail = d
	}
	if enum, ok := m["enum"].([]any); ok && len(enum) > 0 {
		vals := make([]string, 0, len(enum))
		for _, e := range enum {
			vals = append(vals, fmt.Sprint(e))
		}
		detail = strings.TrimSpace(detail + " One of: " + strings.Join(vals, ", ") + ".")
	}
	return kind, strings.TrimSpace(detail)
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func writeBudget(b *strings.Builder, res core.Resources, approval string) {
	limit := time.Duration(res.MaxRuntime) * time.Second
	remaining := limit - time.Duration(res.ElapsedSec)*time.Second
	fmt.Fprintf(b, "Remaining: %d tokens, $%.4f spend, %s wall time.\n",
		res.MaxTokens-res.UsedTokens, res.MaxCost-res.UsedCost, formatDuration(remaining))
	switch approval {
	case core.ApprovalAlways:
		b.WriteString("Approval policy: always. Actions are submitted for human approval before they run; a denial returns a tool result explaining why, and you may choose another approach.\n")
	case core.ApprovalNever:
		b.WriteString("Approval policy: never. Actions are not interrupted for approval; the sandbox and budgets remain enforced.\n")
	default:
		b.WriteString("Approval policy: sensitive. Destructive commands (such as rm -rf or sudo), writes outside the workspace and network use when disabled are submitted for human approval. A denial returns a tool result explaining why, and you may choose another approach.\n")
	}
	if res.MaxCost > 0 {
		fmt.Fprintf(b, "Hard limits: %d tokens, $%.2f, %s.\n", res.MaxTokens, res.MaxCost, formatDuration(limit))
	}
}

func formatDuration(d time.Duration) string {
	if d <= 0 {
		return "none left"
	}
	if d >= time.Hour {
		return fmt.Sprintf("%.1fh", d.Hours())
	}
	if d >= time.Minute {
		return fmt.Sprintf("%.0fm", d.Minutes())
	}
	return fmt.Sprintf("%.0fs", d.Seconds())
}

func formatSeconds(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%.0fs", d.Seconds())
}
