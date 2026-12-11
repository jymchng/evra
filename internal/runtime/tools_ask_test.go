package runtime_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jymchng/onlybash/internal/core"
	"github.com/jymchng/onlybash/internal/model"
	"github.com/jymchng/onlybash/internal/runtime"
)

func askArgs(header string, opts ...string) map[string]any {
	var options []map[string]string
	for _, o := range opts {
		options = append(options, map[string]string{"label": o, "description": o + " it is"})
	}
	return map[string]any{"questions": []map[string]any{{
		"question": "Which " + header + "?", "header": header, "options": options, "multiSelect": false,
	}}}
}

func toolResults(req model.Request) []string {
	var out []string
	for _, m := range req.Messages {
		if m.Role == model.RoleTool {
			out = append(out, m.Content)
		}
	}
	return out
}

func TestAskUserQuestion(t *testing.T) {
	t.Parallel()
	var asked []core.Question
	tr := newTestRun(t,
		toolTurn(call("c1", "ask_user_question", askArgs("Library", "React", "Vue")),
			call("c2", "ask_user_question", askArgs("Way too long header", "A", "B")),
			call("c3", "ask_user_question", askArgs("One", "Only"))),
		textTurn("ok", model.Usage{InputTokens: 10, OutputTokens: 2}),
	)
	tr.cfg.Ask = func(_ context.Context, qs []core.Question) (map[string]string, error) {
		asked = append(asked, qs...)
		return map[string]string{qs[0].Question: "Svelte"}, nil
	}
	if _, err := tr.engine.Run(context.Background(), tr.cfg); err != nil {
		t.Fatal(err)
	}
	if toolNamed(tr.script.requests[0], "ask_user_question") == nil {
		t.Fatal("tool not offered")
	}
	if len(asked) != 1 || asked[0].Header != "Library" || len(asked[0].Options) != 2 {
		t.Fatalf("asked %+v", asked)
	}
	res := toolResults(tr.script.requests[1])
	if !strings.Contains(res[0], `User has answered your questions: \"Which Library?\"=\"Svelte\"`) {
		t.Fatalf("answer: %s", res[0])
	}
	if !strings.Contains(res[1], "header must be 1 to 12") || !strings.Contains(res[2], "want 2 to 4 options") {
		t.Fatalf("validation: %v", res[1:])
	}
}

func TestAskUserQuestionDeclinedAndAbsent(t *testing.T) {
	t.Parallel()
	tr := newTestRun(t,
		toolTurn(call("c1", "ask_user_question", askArgs("Color", "Red", "Blue"))),
		textTurn("ok", model.Usage{InputTokens: 10, OutputTokens: 2}),
	)
	tr.cfg.Ask = func(context.Context, []core.Question) (map[string]string, error) { return nil, runtime.ErrDeclined }
	if _, err := tr.engine.Run(context.Background(), tr.cfg); err != nil {
		t.Fatal(err)
	}
	if res := toolResults(tr.script.requests[1]); !strings.Contains(res[0], "declined") {
		t.Fatalf("declined: %v", res)
	}

	none := newTestRun(t, textTurn("ok", model.Usage{InputTokens: 10, OutputTokens: 2}))
	if _, err := none.engine.Run(context.Background(), none.cfg); err != nil {
		t.Fatal(err)
	}
	if toolNamed(none.script.requests[0], "ask_user_question") != nil {
		t.Fatal("offered without anyone to ask")
	}
}
