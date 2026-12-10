package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/jymchng/evra/internal/core"
	"github.com/jymchng/evra/internal/model"
)

// checkpointEvery is how many turns pass between routine checkpoints. A tool
// error forces a checkpoint regardless.
const checkpointEvery = 5

// EngineImpl is the Freehand execution loop. One engine may be reused for
// successive runs; Pause, Resume and Cancel apply to the run in progress and
// are safe to call concurrently.
type EngineImpl struct {
	maxToolOutput    int
	temperature      float64
	maxTokensPerTurn int
	delegator        Delegator

	pauseMu  sync.Mutex
	paused   bool
	resumeCh chan struct{}

	cancel    atomic.Bool
	runMu     sync.Mutex
	runCancel context.CancelFunc
	seq       atomic.Int64
}

// Pause asks the loop to wait before starting the next turn. Pausing before a
// run starts holds its first turn until Resume.
func (e *EngineImpl) Pause() {
	e.pauseMu.Lock()
	defer e.pauseMu.Unlock()
	if !e.paused {
		e.paused = true
		e.resumeCh = make(chan struct{})
	}
}

// NewEngine constructs an Engine. Options that are unset receive safe
// defaults: 64 KiB tool output, temperature 0.7 and 8192 completion tokens.
// Use SetDelegator (or WrapDelegator) to enable the task tool.
func NewEngine(opts Options) *EngineImpl {
	e := &EngineImpl{
		maxToolOutput:    opts.MaxToolOutputBytes,
		temperature:      opts.Temperature,
		maxTokensPerTurn: opts.MaxTokensPerTurn,
	}
	if e.maxToolOutput <= 0 {
		e.maxToolOutput = 64 * 1024
	}
	if e.temperature <= 0 {
		e.temperature = 0.7
	}
	if e.maxTokensPerTurn <= 0 {
		e.maxTokensPerTurn = 8192
	}
	return e
}

// SetDelegator installs the delegator used by the task tool. Passing nil
// unregisters the tool.
func (e *EngineImpl) SetDelegator(d Delegator) { e.delegator = d }

var _ Engine = (*EngineImpl)(nil)

// Resume clears a pause and wakes a waiting loop.
func (e *EngineImpl) Resume() {
	e.pauseMu.Lock()
	defer e.pauseMu.Unlock()
	if e.paused {
		e.paused = false
		if e.resumeCh != nil {
			close(e.resumeCh)
			e.resumeCh = nil
		}
	}
}

// Cancel stops the run at the next safe point. It also unblocks a paused loop
// and cancels in-flight model and tool calls.
func (e *EngineImpl) Cancel() {
	e.cancel.Store(true)
	e.pauseMu.Lock()
	e.paused = false
	if e.resumeCh != nil {
		close(e.resumeCh)
		e.resumeCh = nil
	}
	e.pauseMu.Unlock()
	e.runMu.Lock()
	cf := e.runCancel
	e.runMu.Unlock()
	if cf != nil {
		cf()
	}
}

func (e *EngineImpl) setRunCancel(cf context.CancelFunc) {
	e.runMu.Lock()
	e.runCancel = cf
	e.runMu.Unlock()
}

func (e *EngineImpl) waitIfPaused(ctx context.Context) error {
	for {
		e.pauseMu.Lock()
		if !e.paused {
			e.pauseMu.Unlock()
			if e.cancel.Load() {
				return ErrCancelled
			}
			return nil
		}
		ch := e.resumeCh
		e.pauseMu.Unlock()
		if e.cancel.Load() {
			return ErrCancelled
		}
		select {
		case <-ch:
		case <-ctx.Done():
			if e.cancel.Load() {
				return ErrCancelled
			}
			return ctx.Err()
		}
	}
}

// runState holds per-run collaborators so the engine itself stays stateless.
type runState struct {
	cfg       *Config
	exec      core.ExecutionConfig
	ws        *Workspace
	tr        *Transcript
	meter     *BudgetMeter
	tools     *toolRegistry
	startedAt time.Time
	turn      int
	lastStep  string
}

// Run executes the Freehand loop for one task.
func (e *EngineImpl) Run(ctx context.Context, cfg Config) (*Result, error) {
	if cfg.Provider == nil {
		return nil, ErrNoModel
	}
	now := func() time.Time { return e.now(&cfg) }
	startedAt := now()

	// A pause requested before Run begins holds the first turn until Resume,
	// and a Cancel requested before the run starts is honoured by the loop
	// below. The cancel flag is cleared when this run ends so it cannot leak
	// into a later run.
	runCtx, cancel := context.WithCancel(ctx)
	e.setRunCancel(cancel)
	defer func() {
		e.setRunCancel(nil)
		cancel()
		e.cancel.Store(false)
	}()

	exec := effectiveExecution(&cfg)
	ws, tr, err := e.openRun(&cfg, exec, now())
	if err != nil {
		return nil, err
	}

	st := &runState{
		cfg:       &cfg,
		exec:      exec,
		ws:        ws,
		tr:        tr,
		meter:     NewMeter(exec, startedAt),
		tools:     e.buildTools(&cfg, ws, tr),
		startedAt: startedAt,
	}
	e.transitionTask(&cfg, core.TaskRunning, "", "")
	e.emit(&cfg, "task.started", map[string]any{"mode": string(exec.Mode)})

	tr.Append(TranscriptEntry{
		Role:      model.RoleUser,
		Content:   cfg.Prompt,
		Timestamp: now(),
	})
	if err := tr.Save(); err != nil {
		return nil, fmt.Errorf("runtime: save transcript: %w", err)
	}

	result := &Result{}
	finalize := func(err error) (*Result, error) {
		result.Turns = st.meter.Turns()
		result.Usage = st.meter.Usage()
		result.Cost = st.meter.Cost()
		result.Elapsed = now().Sub(startedAt)
		return result, err
	}

	for {
		if e.cancel.Load() || runCtx.Err() != nil {
			_ = e.checkpoint(runCtx, st, "cancelled")
			e.transitionTask(&cfg, core.TaskCancelled, "", "cancelled")
			e.emit(&cfg, "task.cancelled", map[string]any{"turn": st.turn})
			result.Cancelled = true
			return finalize(fmt.Errorf("%w: stopped after turn %d", ErrCancelled, st.turn))
		}

		if err := e.waitIfPaused(runCtx); err != nil {
			if errors.Is(err, ErrCancelled) || runCtx.Err() != nil {
				_ = e.checkpoint(runCtx, st, "cancelled")
				e.transitionTask(&cfg, core.TaskCancelled, "", "cancelled")
				e.emit(&cfg, "task.cancelled", map[string]any{"turn": st.turn})
				result.Cancelled = true
				return finalize(fmt.Errorf("%w: stopped after turn %d", ErrCancelled, st.turn))
			}
			return finalize(fmt.Errorf("runtime: %w", err))
		}

		// A pause that was cleared by Cancel returns without error from the
		// wait; re-check before starting another turn.
		if e.cancel.Load() || runCtx.Err() != nil {
			_ = e.checkpoint(runCtx, st, "cancelled")
			e.transitionTask(&cfg, core.TaskCancelled, "", "cancelled")
			e.emit(&cfg, "task.cancelled", map[string]any{"turn": st.turn})
			result.Cancelled = true
			return finalize(fmt.Errorf("%w: stopped after turn %d", ErrCancelled, st.turn))
		}

		if err := budgetBreach(st.meter, now()); err != nil {
			_ = e.checkpoint(runCtx, st, "budget_exceeded")
			e.transitionTask(&cfg, core.TaskFailed, "", err.Error())
			e.emit(&cfg, "task.failed", map[string]any{"error": err.Error(), "turn": st.turn})
			return finalize(err)
		}

		if err := st.meter.ReserveTurn(); err != nil {
			_ = e.checkpoint(runCtx, st, "max_turns")
			e.transitionTask(&cfg, core.TaskFailed, "", err.Error())
			e.emit(&cfg, "task.failed", map[string]any{"error": err.Error(), "turn": st.turn})
			return finalize(err)
		}
		st.turn = st.meter.Turns()
		st.lastStep = fmt.Sprintf("turn-%d", st.turn)

		e.emit(&cfg, "turn.start", map[string]any{
			"turn":   st.turn,
			"mode":   string(exec.Mode),
			"budget": resourcesMap(st.meter.Snapshot(now())),
		})

		system := e.systemPrompt(&cfg, st, now())
		if len(system) > effectiveMaxInputBytes(exec) {
			// Emergency guard for tiny contexts; the model normally prunes its
			// own memory via the transcript tool.
			_ = tr.Prune(effectiveMaxInputBytes(exec) / 2)
			_ = tr.Save()
			e.emit(&cfg, "memory.updated", map[string]any{"action": "auto_prune", "entries": tr.Len()})
			system = e.systemPrompt(&cfg, st, now())
		}
		req := model.Request{
			System:      system,
			Messages:    transcriptMessages(tr),
			Tools:       st.tools.schemas(),
			MaxTokens:   e.maxTokensPerTurn,
			Temperature: e.temperature,
		}
		resp, err := cfg.Provider.Complete(runCtx, req)
		if err != nil {
			if e.cancel.Load() || runCtx.Err() != nil || errors.Is(err, context.Canceled) {
				_ = e.checkpoint(runCtx, st, "cancelled")
				e.transitionTask(&cfg, core.TaskCancelled, "", "cancelled")
				e.emit(&cfg, "task.cancelled", map[string]any{"turn": st.turn})
				result.Cancelled = true
				return finalize(fmt.Errorf("%w: model call interrupted: %v", ErrCancelled, err))
			}
			if errors.Is(err, context.DeadlineExceeded) {
				werr := fmt.Errorf("%w: model call exceeded the run deadline: %v", ErrBudgetExceeded, err)
				_ = e.checkpoint(runCtx, st, "budget_exceeded")
				e.transitionTask(&cfg, core.TaskFailed, "", werr.Error())
				e.emit(&cfg, "task.failed", map[string]any{"error": werr.Error(), "turn": st.turn})
				return finalize(werr)
			}
			werr := fmt.Errorf("runtime: model turn %d: %w", st.turn, err)
			_ = e.checkpoint(runCtx, st, "failed")
			e.transitionTask(&cfg, core.TaskFailed, "", werr.Error())
			e.emit(&cfg, "task.failed", map[string]any{"error": werr.Error(), "turn": st.turn})
			return finalize(werr)
		}
		if resp == nil {
			resp = &model.Response{}
		}

		if err := st.meter.Add(resp.Usage, cfg.Pricing, now()); err != nil {
			_ = e.checkpoint(runCtx, st, "budget_exceeded")
			e.transitionTask(&cfg, core.TaskFailed, "", err.Error())
			e.emit(&cfg, "task.failed", map[string]any{"error": err.Error(), "turn": st.turn})
			return finalize(err)
		}

		text := resp.Message.Content
		e.emitDeltas(&cfg, text, st.turn)

		assistant := TranscriptEntry{
			Role:      model.RoleAssistant,
			Content:   text,
			ToolCalls: resp.Message.ToolCalls,
			Timestamp: now(),
		}
		tr.Append(assistant)

		if len(resp.Message.ToolCalls) == 0 {
			result.Output = text
			_ = tr.Save()
			_ = e.checkpoint(runCtx, st, "completed")
			e.transitionTask(&cfg, core.TaskCompleted, text, "")
			e.emit(&cfg, "task.completed", completionPayload(st, text))
			return finalize(nil)
		}

		toolErrored := false
		finished := false
		for _, call := range resp.Message.ToolCalls {
			if e.cancel.Load() || runCtx.Err() != nil {
				break
			}
			e.emit(&cfg, "tool.start", map[string]any{
				"tool_call_id": call.ID,
				"tool":         call.Name,
				"name":         call.Name,
				"command":      commandPreview(call.Name, call.Arguments),
				"arguments":    call.Arguments,
				"turn":         st.turn,
			})
			toolStart := now()
			out := st.tools.dispatch(runCtx, call)
			payload := out.encode()
			if len(payload) > e.toolOutputBudget(&cfg) {
				payload, _ = truncateOutput(payload, e.toolOutputBudget(&cfg), "tool result")
			}
			e.emit(&cfg, "tool.end", map[string]any{
				"tool_call_id": call.ID,
				"name":         call.Name,
				"is_error":     out.IsError,
				"duration_ms":  now().Sub(toolStart).Milliseconds(),
				"turn":         st.turn,
			})
			if out.IsError {
				toolErrored = true
			}
			tr.Append(TranscriptEntry{
				Role:       model.RoleTool,
				Content:    payload,
				ToolCallID: call.ID,
				Name:       call.Name,
				Timestamp:  now(),
			})
			if call.Name == "finish" && !out.IsError {
				finished = true
				if answer, ok := out.Data["answer"].(string); ok {
					result.Output = answer
				}
				break
			}
		}

		if err := tr.Save(); err != nil {
			return finalize(fmt.Errorf("runtime: save transcript: %w", err))
		}

		if finished {
			_ = e.checkpoint(runCtx, st, "completed")
			e.transitionTask(&cfg, core.TaskCompleted, result.Output, "")
			e.emit(&cfg, "task.completed", completionPayload(st, result.Output))
			return finalize(nil)
		}

		if toolErrored {
			_ = e.checkpoint(runCtx, st, "tool_error")
		}
		if st.turn%checkpointEvery == 0 {
			_ = e.checkpoint(runCtx, st, "running")
		}
	}
}

// openRun validates the workspace and loads (or creates) the transcript.
func (e *EngineImpl) openRun(cfg *Config, exec core.ExecutionConfig, now time.Time) (*Workspace, *Transcript, error) {
	if cfg.Workspace == "" {
		return nil, nil, errors.New("runtime: config.Workspace is required")
	}
	abs, err := filepath.Abs(cfg.Workspace)
	if err != nil {
		return nil, nil, fmt.Errorf("runtime: resolve workspace: %w", err)
	}
	sessionID := ""
	if cfg.Session != nil {
		sessionID = cfg.Session.ID
	}
	ws := &Workspace{
		Root:      abs,
		SessionID: sessionID,
		Workspace: abs,
		Artifact:  filepath.Join(abs, "artifact"),
		Memory:    filepath.Join(abs, "memory"),
	}
	for _, dir := range []string{ws.Artifact, ws.Memory} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, nil, fmt.Errorf("runtime: create %s: %w", dir, err)
		}
	}
	transcriptPath := cfg.TranscriptPath
	if transcriptPath == "" {
		transcriptPath = ws.TranscriptPath()
		cfg.TranscriptPath = transcriptPath
	}
	tr, err := loadOrCreateTranscript(transcriptPath)
	if err != nil {
		return nil, nil, fmt.Errorf("runtime: load transcript: %w", err)
	}
	if err := ensureTranscriptFile(tr); err != nil {
		return nil, nil, fmt.Errorf("runtime: create transcript: %w", err)
	}
	return ws, tr, nil
}

// systemPrompt builds the per-turn prompt from the remaining budget.
func (e *EngineImpl) systemPrompt(cfg *Config, st *runState, now time.Time) string {
	prompt := BuildSystemPrompt(PromptContext{
		Mode:           st.exec.Mode,
		WorkspaceRoot:  st.ws.Workspace,
		SessionID:      st.ws.SessionID,
		TranscriptPath: st.tr.Path(),
		ArtifactDir:    st.ws.Artifact,
		Executor:       executorName(cfg),
		Tools:          st.tools.schemas(),
		DefaultTimeout: defaultTimeout(cfg),
		MaxToolOutput:  e.toolOutputBudget(cfg),
		ApprovalPolicy: e.approvalPolicy(cfg),
		Budget:         st.meter.Snapshot(now),
	})
	if cfg.Agent != nil && cfg.Agent.SystemPrompt != "" {
		prompt = cfg.Agent.SystemPrompt + "\n\n" + prompt
	}
	return prompt
}

func executorName(cfg *Config) string {
	if cfg.Executor == nil {
		return ""
	}
	return cfg.Executor.Name()
}

func (e *EngineImpl) emitDeltas(cfg *Config, text string, turn int) {
	const chunk = 96
	for i := 0; i < len(text); {
		end := i + chunk
		if end > len(text) {
			end = len(text)
		}
		for end < len(text) && !utf8.RuneStart(text[end]) {
			end++
		}
		e.emit(cfg, "model.delta", map[string]any{"text": text[i:end], "turn": turn})
		i = end
	}
}

func (e *EngineImpl) emit(cfg *Config, kind string, data map[string]any) {
	if cfg == nil || cfg.Events == nil {
		return
	}
	ev := core.Event{
		ID:   core.NewID(core.PrefixEvent),
		Type: kind,
		Data: data,
		At:   e.now(cfg),
		Seq:  e.seq.Add(1),
	}
	if cfg.Task != nil {
		ev.TaskID = cfg.Task.ID
	}
	if cfg.Session != nil {
		ev.SessionID = cfg.Session.ID
	}
	cfg.Events(ev)
}

// checkpoint persists operational state and emits task.checkpoint. Errors are
// returned for callers that care; the loop treats checkpointing as best-effort.
func (e *EngineImpl) checkpoint(ctx context.Context, st *runState, state string) error {
	if st.cfg.Checkpoints == nil {
		return nil
	}
	ck := &core.Checkpoint{
		ID:                core.NewID(core.PrefixCheckpoint),
		TranscriptRef:     transcriptRef(st.tr.Path()),
		WorkspaceRef:      transcriptRef(st.ws.Workspace),
		ExecutionState:    state,
		LastCompletedStep: st.lastStep,
		Turn:              st.turn,
		Resources:         st.meter.Snapshot(e.now(st.cfg)),
		CreatedAt:         e.now(st.cfg),
	}
	if st.cfg.Session != nil {
		ck.SessionID = st.cfg.Session.ID
	}
	if st.cfg.Task != nil {
		ck.TaskID = st.cfg.Task.ID
	}
	if err := st.cfg.Checkpoints.Save(ctx, ck); err != nil {
		return fmt.Errorf("runtime: save checkpoint: %w", err)
	}
	e.emit(st.cfg, "task.checkpoint", map[string]any{
		"checkpoint_id": ck.ID,
		"turn":          ck.Turn,
		"state":         state,
	})
	return nil
}

// budgetBreach reports an exhausted budget before a turn starts.
func budgetBreach(m *BudgetMeter, now time.Time) error {
	snap := m.Snapshot(now)
	tokens, cost, runtime := snap.Remaining(now)
	var breaches []string
	if snap.MaxTokens > 0 && tokens <= 0 {
		breaches = append(breaches, fmt.Sprintf("tokens exhausted (%d)", tokens))
	}
	if snap.MaxCost > 0 && cost <= 0 {
		breaches = append(breaches, fmt.Sprintf("cost exhausted ($%.4f)", cost))
	}
	if snap.MaxRuntime > 0 && runtime <= 0 {
		breaches = append(breaches, "wall time exhausted")
	}
	if len(breaches) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %v", ErrBudgetExceeded, breaches)
}

// effectiveExecution merges the run, task and agent execution configs, with
// the run-level config winning, then fills unset fields from safe defaults.
func effectiveExecution(cfg *Config) core.ExecutionConfig {
	def := core.DefaultExecutionConfig()
	out := def
	merge := func(src core.ExecutionConfig) {
		if src.Mode.Valid() {
			out.Mode = src.Mode
		}
		if src.MaxRuntimeSec > 0 {
			out.MaxRuntimeSec = src.MaxRuntimeSec
		}
		if src.MaxBudgetUSD > 0 {
			out.MaxBudgetUSD = src.MaxBudgetUSD
		}
		if src.MaxTokens > 0 {
			out.MaxTokens = src.MaxTokens
		}
		if src.MaxTurns > 0 {
			out.MaxTurns = src.MaxTurns
		}
		if src.MaxToolOutput > 0 {
			out.MaxToolOutput = src.MaxToolOutput
		}
		if src.ApprovalPolicy != "" {
			out.ApprovalPolicy = src.ApprovalPolicy
		}
	}
	if cfg.Agent != nil {
		merge(cfg.Agent.Execution)
	}
	if cfg.Task != nil {
		merge(cfg.Task.Execution)
	}
	merge(cfg.Execution)
	return out
}

// transitionTask advances the task state through the canonical state machine.
// It is best-effort: an illegal edge is ignored rather than failing the run.
func (e *EngineImpl) transitionTask(cfg *Config, next core.TaskState, output, errMsg string) {
	t := cfg.Task
	if t == nil || t.State == next {
		return
	}
	if _, err := t.State.TransitionTo(next); err != nil {
		return
	}
	t.State = next
	now := e.now(cfg)
	if next == core.TaskCompleted || next == core.TaskFailed || next == core.TaskCancelled {
		t.FinishedAt = &now
	}
	if next == core.TaskCompleted && output != "" {
		t.Result = output
	}
	if errMsg != "" && next == core.TaskFailed {
		t.Error = errMsg
	}
}

// completionPayload is the terminal event body. It carries the final output and
// the resource snapshot so a client can render a finished turn from the stream
// alone.
func completionPayload(st *runState, output string) map[string]any {
	return map[string]any{
		"turn":         st.turn,
		"output":       output,
		"output_bytes": len(output),
		"tokens":       st.meter.Usage().Total(),
		"cost_usd":     st.meter.Cost(),
	}
}

// commandPreview extracts a short, human-readable preview of a tool call so
// progress lines can show what the model is doing.
func commandPreview(tool, rawArgs string) string {
	if rawArgs == "" {
		return ""
	}
	var args map[string]any
	if err := json.Unmarshal([]byte(rawArgs), &args); err != nil {
		return ""
	}
	for _, key := range []string{"command", "path", "action", "agent_id"} {
		if v, ok := args[key].(string); ok && v != "" {
			if len(v) > 120 {
				return v[:120] + "…"
			}
			return v
		}
	}
	return ""
}

// transcriptMessages converts transcript entries into model messages.
func transcriptMessages(tr *Transcript) []model.Message {
	entries := tr.Entries()
	msgs := make([]model.Message, 0, len(entries))
	for _, entry := range entries {
		msg := model.Message{
			Role:       entry.Role,
			Content:    entry.Content,
			ToolCalls:  entry.ToolCalls,
			ToolCallID: entry.ToolCallID,
			Name:       entry.Name,
		}
		msgs = append(msgs, msg)
	}
	return msgs
}

func resourcesMap(r core.Resources) map[string]any {
	return map[string]any{
		"max_tokens":  r.MaxTokens,
		"used_tokens": r.UsedTokens,
		"max_cost":    r.MaxCost,
		"used_cost":   r.UsedCost,
		"max_runtime": r.MaxRuntime,
		"elapsed_sec": r.ElapsedSec,
	}
}

// maxInputBytes is the emergency transcript budget: a quarter of the token
// budget, at roughly four bytes per token. Zero disables the guard.
func effectiveMaxInputBytes(exec core.ExecutionConfig) int {
	if exec.MaxTokens <= 0 {
		return 0
	}
	budget := int(exec.MaxTokens) / 4
	if budget <= 0 {
		return 0
	}
	return budget
}
