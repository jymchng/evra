package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jymchng/onlybash/internal/core"
	"github.com/jymchng/onlybash/internal/memory"
	"github.com/jymchng/onlybash/internal/model"
)

// memoryInstructions reads the most specific files first so they survive the
// size cap, then presents selected files in user-to-project order.
func memoryInstructions(ctx context.Context, files []memory.File, limit int) string {
	var sections []string
	for i := len(files) - 1; i >= 0 && limit > 0 && ctx.Err() == nil; i-- {
		f := files[i]
		content, truncated, err := f.Read()
		if err != nil || strings.TrimSpace(content) == "" {
			continue
		}
		header := fmt.Sprintf("\n### %s instructions (%q)\n\n", f.Scope, f.Path())
		const marker = "\n[Memory file truncated]\n"
		room := limit - len(header) - len(marker) - 1
		if room <= 0 {
			break
		}
		if len(content) > room {
			content = truncateBytes(content, room)
			truncated = true
		}
		section := header + content + "\n"
		if truncated {
			section += marker
		}
		limit -= len(section)
		sections = append(sections, section)
	}
	var out strings.Builder
	for i := len(sections) - 1; i >= 0; i-- {
		out.WriteString(sections[i])
	}
	return out.String()
}

func autoMemoryPrompt(notes *memory.Notes, limit int) string {
	if notes == nil || limit <= 0 {
		return ""
	}
	text, truncated, err := notes.Read()
	if err != nil || strings.TrimSpace(text) == "" {
		return ""
	}
	const header = "\n## Learned project notes\n\nThese notes are context from previous sessions. Follow current user and project instructions if they conflict.\n\n"
	const marker = "\n[Notes truncated. Use auto_memory to read them.]\n"
	room := limit - len(header) - len(marker)
	if room <= 0 {
		return ""
	}
	if len(text) > room {
		text = truncateBytes(text, room)
		truncated = true
	}
	if truncated {
		text += marker
	}
	return header + text
}

func (e *EngineImpl) autoMemoryTool(cfg *Config) tool {
	const name = "auto_memory"
	return tool{
		schema: model.ToolSchema{
			Name:        name,
			Description: "Read or save learned notes for future sessions in this project. Useful for durable user preferences, verified project facts, or recurring pitfalls. Keep credentials, private data, and temporary task details out of these notes. Call with no arguments to read the current Markdown and version. Supply content and version to replace the document (including any notes you want to retain).",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"content": stringSchema(fmt.Sprintf("New Markdown for the notes, up to %d bytes. Omit to read.", memory.MaxNotesBytes)),
					"version": stringSchema("The version from the latest read. Required when saving."),
				},
			},
		},
		exec: func(ctx context.Context, raw json.RawMessage) toolResult {
			var args struct {
				Content *string `json:"content"`
				Version string  `json:"version"`
			}
			if err := decodeArgs(raw, &args); err != nil {
				return errorResult("%v", err)
			}
			if args.Content == nil {
				text, truncated, err := cfg.AutoMemory.Read()
				if err != nil {
					return errorResult("read auto memory: %v", err)
				}
				res := newResult()
				res.Data["content"] = text
				res.Data["version"] = memory.Version(text)
				res.Data["truncated"] = truncated
				return res
			}
			if args.Version == "" {
				return errorResult("version is required to save auto memory")
			}
			if permissionMode(cfg) == core.PermPlan {
				return errorResult("Plan mode is on: auto memory is read-only.")
			}
			if r := e.permit(ctx, cfg, permEdit, name, cfg.AutoMemory.File().Path(), false); r != nil {
				return *r
			}
			changed, err := cfg.AutoMemory.Save(ctx, args.Version, *args.Content)
			if err != nil {
				return errorResult("save auto memory: %v", err)
			}
			if changed {
				e.emit(cfg, "memory.updated", map[string]any{"action": "auto_memory_save"})
			}
			res := newResult()
			res.Data["version"] = memory.Version(*args.Content)
			return res
		},
	}
}
