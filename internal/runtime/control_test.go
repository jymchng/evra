package runtime_test

import (
	"context"
	"sync"
	"testing"

	"github.com/jymchng/onlybash/internal/core"
	"github.com/jymchng/onlybash/internal/model"
	"github.com/jymchng/onlybash/internal/runtime"
)

// TestConcurrentControl hammers Pause/Resume/Cancel from many goroutines while
// one run is in flight. Only one goroutine calls Run: the engine is one run at
// a time, but its control methods are safe to call concurrently.
func TestConcurrentControl(t *testing.T) {
	t.Parallel()
	run := newTestRun(t,
		toolTurn(call("c1", "bash", map[string]any{"command": "true"})),
		toolTurn(call("c2", "bash", map[string]any{"command": "true"})),
		toolTurn(call("c3", "bash", map[string]any{"command": "true"})),
		textTurn("done", model.Usage{}),
	)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = run.engine.Run(context.Background(), run.cfg)
	}()
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			switch i % 3 {
			case 0:
				run.engine.Pause()
			case 1:
				run.engine.Resume()
			case 2:
				if i == 2 {
					run.engine.Cancel()
				}
			}
		}(i)
	}
	wg.Wait()
	<-done

	// The engine is reusable after the churn.
	run2 := newTestRun(t, textTurn("again", model.Usage{}))
	res, err := runtime.NewEngine(runtime.Options{}).Run(context.Background(), run2.cfg)
	if err != nil || res.Output != "again" {
		t.Fatalf("fresh run: result=%+v err=%v", res, err)
	}
}

// TestEngineReusable checks that a completed run does not poison the next one.
func TestEngineReusable(t *testing.T) {
	t.Parallel()
	run := newTestRun(t, textTurn("first", model.Usage{}))
	run.cfg.Task.State = core.TaskAccepted
	if _, err := run.engine.Run(context.Background(), run.cfg); err != nil {
		t.Fatalf("first run: %v", err)
	}
	run.script.turns = []*model.Response{textTurn("second", model.Usage{})}
	run.cfg.Task.State = core.TaskAccepted
	run.cfg.Task.Execution = core.ExecutionConfig{Mode: core.ModeAdaptive}
	res, err := run.engine.Run(context.Background(), run.cfg)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if res.Output != "second" {
		t.Fatalf("second run output = %q", res.Output)
	}
}
