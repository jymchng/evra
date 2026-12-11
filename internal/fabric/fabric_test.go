package fabric

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jymchng/onlybash/internal/core"
)

func newTestFabric(t *testing.T, cfg Config) Fabric {
	t.Helper()
	if cfg.Transport == "" {
		cfg.Transport = "memory"
	}
	if cfg.LeaseTTL == 0 {
		cfg.LeaseTTL = time.Minute
	}
	f, err := New(cfg, newFakeStore())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// registerSession registers a session through the fabric registry.
func registerSession(t *testing.T, f Fabric, id, agent string) {
	t.Helper()
	sess := &core.Session{
		ID:       id,
		AgentID:  agent,
		Status:   core.SessionIdle,
		Endpoint: core.Endpoint{Transport: "memory", Subject: core.SubjectFor(id)},
	}
	if err := f.Registry().Register(context.Background(), sess, time.Minute); err != nil {
		t.Fatalf("Register %s: %v", id, err)
	}
}

func newEnvelope(id string, dest core.Party) *core.Message {
	return &core.Message{
		ProtocolVersion: core.ProtocolVersion,
		MessageID:       id,
		Source:          core.Party{SessionID: "ses_sender", AgentID: "sender-agent"},
		Destination:     dest,
		Type:            core.MsgTaskSubmit,
		Payload:         map[string]any{"task": "do the thing"},
		Delivery:        core.Delivery{Mode: core.DeliveryBestEffort},
		Timestamp:       core.Now(),
	}
}

func TestNewRejectsUnknownTransport(t *testing.T) {
	t.Parallel()
	if _, err := New(Config{Transport: "carrier-pigeon"}, newFakeStore()); err == nil {
		t.Fatal("New: want error for unknown transport")
	}
}

func TestNewRequiresStore(t *testing.T) {
	t.Parallel()
	if _, err := New(Config{Transport: "memory"}, nil); err == nil {
		t.Fatal("New: want error for nil store")
	}
}

func TestSendResolvesSessionAndDelivers(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newTestFabric(t, Config{})
	registerSession(t, f, "ses_dst", "agent-dst")

	var got *core.Message
	var mu sync.Mutex
	sub, err := f.Receive(ctx, "ses_dst", func(_ context.Context, m *core.Message) error {
		mu.Lock()
		got = m
		mu.Unlock()
		return nil
	})
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	defer sub.Unsubscribe()

	if err := f.Send(ctx, newEnvelope("msg_1", core.Party{SessionID: "ses_dst"})); err != nil {
		t.Fatalf("Send: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if got == nil || got.MessageID != "msg_1" {
		t.Fatalf("delivered = %v, want msg_1", got)
	}
	if got.Payload["task"] != "do the thing" {
		t.Errorf("payload lost in delivery: %v", got.Payload)
	}
}

func TestSendResolvesAgentToBestSession(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newTestFabric(t, Config{})
	registerSession(t, f, "ses_running", "agent-x")
	registerSession(t, f, "ses_idle", "agent-x")

	// Mark one running so the idle one is preferred.
	if err := UpdateSessionStatus(ctx, f.Registry(), "ses_running", core.SessionRunning); err != nil {
		t.Fatalf("UpdateSessionStatus: %v", err)
	}

	var idleGot, runningGot atomic.Int32
	subIdle, err := f.Receive(ctx, "ses_idle", func(context.Context, *core.Message) error {
		idleGot.Add(1)
		return nil
	})
	if err != nil {
		t.Fatalf("Receive idle: %v", err)
	}
	defer subIdle.Unsubscribe()
	subRun, err := f.Receive(ctx, "ses_running", func(context.Context, *core.Message) error {
		runningGot.Add(1)
		return nil
	})
	if err != nil {
		t.Fatalf("Receive running: %v", err)
	}
	defer subRun.Unsubscribe()

	if err := f.Send(ctx, newEnvelope("msg_1", core.Party{AgentID: "agent-x"})); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if idleGot.Load() != 1 || runningGot.Load() != 0 {
		t.Fatalf("idle=%d running=%d, want delivery to the idle session", idleGot.Load(), runningGot.Load())
	}
}

func TestSendNoRoute(t *testing.T) {
	t.Parallel()
	f := newTestFabric(t, Config{})
	err := f.Send(context.Background(), newEnvelope("msg_1", core.Party{AgentID: "nobody"}))
	if !errors.Is(err, ErrNoRoute) {
		t.Fatalf("Send: err = %v, want ErrNoRoute", err)
	}
}

func TestSendRejectsExpired(t *testing.T) {
	t.Parallel()
	f := newTestFabric(t, Config{})
	registerSession(t, f, "ses_dst", "agent-dst")

	m := newEnvelope("msg_1", core.Party{SessionID: "ses_dst"})
	m.Delivery.ExpiresAt = time.Now().Add(-time.Second)
	err := f.Send(context.Background(), m)
	if !errors.Is(err, ErrExpired) {
		t.Fatalf("Send: err = %v, want ErrExpired", err)
	}
}

func TestSendAcceptsFutureExpiry(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newTestFabric(t, Config{})
	registerSession(t, f, "ses_dst", "agent-dst")
	sub, err := f.Receive(ctx, "ses_dst", func(context.Context, *core.Message) error { return nil })
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	defer sub.Unsubscribe()

	m := newEnvelope("msg_1", core.Party{SessionID: "ses_dst"})
	m.Delivery.ExpiresAt = time.Now().Add(time.Hour)
	if err := f.Send(ctx, m); err != nil {
		t.Fatalf("Send: %v", err)
	}
}

func TestSendEnforcesHopLimit(t *testing.T) {
	t.Parallel()
	f := newTestFabric(t, Config{})
	m := newEnvelope("msg_1", core.Party{SessionID: "ses_dst"})
	m.Hops = core.MaxHops + 1
	if err := f.Send(context.Background(), m); !errors.Is(err, ErrHopLimit) {
		t.Fatalf("Send: err = %v, want ErrHopLimit", err)
	}
}

func TestSendRejectsInvalidEnvelope(t *testing.T) {
	t.Parallel()
	f := newTestFabric(t, Config{})
	tests := []struct {
		name string
		mut  func(*core.Message)
	}{
		{"missing message id", func(m *core.Message) { m.MessageID = "" }},
		{"missing type", func(m *core.Message) { m.Type = "" }},
		{"missing source", func(m *core.Message) { m.Source = core.Party{} }},
		{"missing destination", func(m *core.Message) { m.Destination = core.Party{} }},
		{"bad delivery mode", func(m *core.Message) { m.Delivery.Mode = "smoke_signal" }},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			m := newEnvelope("msg_1", core.Party{SessionID: "ses_dst"})
			tc.mut(m)
			if err := f.Send(context.Background(), m); err == nil {
				t.Fatal("Send: want validation error")
			}
		})
	}
}

func TestSendDeduplicatesReplays(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newTestFabric(t, Config{})
	registerSession(t, f, "ses_dst", "agent-dst")

	var count atomic.Int32
	sub, err := f.Receive(ctx, "ses_dst", func(context.Context, *core.Message) error {
		count.Add(1)
		return nil
	})
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	defer sub.Unsubscribe()

	m := newEnvelope("msg_1", core.Party{SessionID: "ses_dst"})
	m.IdempotencyKey = "task.submit:tsk_1"
	if err := f.Send(ctx, m); err != nil {
		t.Fatalf("first Send: %v", err)
	}
	// Same key, new message id: a replay must be dropped.
	replay := newEnvelope("msg_2", core.Party{SessionID: "ses_dst"})
	replay.IdempotencyKey = "task.submit:tsk_1"
	if err := f.Send(ctx, replay); err != nil {
		t.Fatalf("replayed Send: err = %v, want nil (acked and dropped)", err)
	}
	if n := count.Load(); n != 1 {
		t.Fatalf("handler calls = %d, want 1 (duplicate dropped)", n)
	}
}

func TestSendDedupFallsBackToMessageID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newTestFabric(t, Config{})
	registerSession(t, f, "ses_dst", "agent-dst")

	var count atomic.Int32
	sub, err := f.Receive(ctx, "ses_dst", func(context.Context, *core.Message) error {
		count.Add(1)
		return nil
	})
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	defer sub.Unsubscribe()

	if err := f.Send(ctx, newEnvelope("msg_1", core.Party{SessionID: "ses_dst"})); err != nil {
		t.Fatalf("first Send: %v", err)
	}
	// Replaying the same envelope (same MessageID) is a duplicate.
	if err := f.Send(ctx, newEnvelope("msg_1", core.Party{SessionID: "ses_dst"})); err != nil {
		t.Fatalf("replayed Send: %v", err)
	}
	if n := count.Load(); n != 1 {
		t.Fatalf("handler calls = %d, want 1", n)
	}
}

func TestSendDryRunDoesNotRoute(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newTestFabric(t, Config{})
	registerSession(t, f, "ses_dst", "agent-dst")
	var count atomic.Int32
	sub, err := f.Receive(ctx, "ses_dst", func(context.Context, *core.Message) error {
		count.Add(1)
		return nil
	})
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	defer sub.Unsubscribe()

	m := newEnvelope("msg_1", core.Party{SessionID: "ses_dst"})
	m.Delivery.DryRun = true
	if err := f.Send(ctx, m); err != nil {
		t.Fatalf("Send dry run: %v", err)
	}
	if count.Load() != 0 {
		t.Fatalf("dry run delivered %d messages, want 0", count.Load())
	}
}

func TestDeliverFillsDestination(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newTestFabric(t, Config{})
	registerSession(t, f, "ses_dst", "agent-dst")

	var got atomic.Int32
	sub, err := f.Receive(ctx, "ses_dst", func(context.Context, *core.Message) error {
		got.Add(1)
		return nil
	})
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	defer sub.Unsubscribe()

	m := newEnvelope("msg_1", core.Party{})
	if err := f.Deliver(ctx, core.Party{SessionID: "ses_dst"}, m); err != nil {
		t.Fatalf("Deliver: %v", err)
	}
	if got.Load() != 1 {
		t.Fatalf("delivered %d, want 1", got.Load())
	}
	// Send copies the envelope for routing, so it must not mutate the caller's
	// message; Deliver resolves dest into Destination before publishing.
	if m.Destination.SessionID != "ses_dst" {
		t.Errorf("destination = %v, want ses_dst filled by Deliver", m.Destination)
	}
}

func TestDeliverKeepsExistingDestination(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newTestFabric(t, Config{})
	registerSession(t, f, "ses_dst", "agent-dst")
	sub, err := f.Receive(ctx, "ses_dst", func(context.Context, *core.Message) error { return nil })
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	defer sub.Unsubscribe()

	// Deliver must not override an explicitly addressed message.
	m := newEnvelope("msg_1", core.Party{SessionID: "ses_other"})
	err = f.Deliver(ctx, core.Party{SessionID: "ses_dst"}, m)
	if !errors.Is(err, ErrNoRoute) {
		t.Fatalf("Deliver: err = %v, want ErrNoRoute for the explicit destination", err)
	}
}

func TestPublishBroadcast(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newTestFabric(t, Config{})

	var exact, wildcard atomic.Int32
	subExact, err := f.SubscribeBroadcast(ctx, "agent.task.completed", func(context.Context, *core.Message) error {
		exact.Add(1)
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeBroadcast exact: %v", err)
	}
	defer subExact.Unsubscribe()
	subWild, err := f.SubscribeBroadcast(ctx, "agent.task.*", func(context.Context, *core.Message) error {
		wildcard.Add(1)
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeBroadcast wildcard: %v", err)
	}
	defer subWild.Unsubscribe()

	m := newEnvelope("msg_1", core.Party{AgentID: "listener"})
	m.Type = core.MsgTaskCompleted
	if err := f.Publish(ctx, "agent.task.completed", m); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if exact.Load() != 1 || wildcard.Load() != 1 {
		t.Fatalf("exact=%d wildcard=%d, want both 1", exact.Load(), wildcard.Load())
	}
}

func TestPublishRejectsExpired(t *testing.T) {
	t.Parallel()
	f := newTestFabric(t, Config{})
	m := newEnvelope("msg_1", core.Party{AgentID: "listener"})
	m.Delivery.ExpiresAt = time.Now().Add(-time.Minute)
	if err := f.Publish(context.Background(), "agent.task.completed", m); !errors.Is(err, ErrExpired) {
		t.Fatalf("Publish: err = %v, want ErrExpired", err)
	}
}

func TestReceiveRetriesThenDrops(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newTestFabric(t, Config{})
	registerSession(t, f, "ses_dst", "agent-dst")

	var attempts atomic.Int32
	sub, err := f.Receive(ctx, "ses_dst", func(context.Context, *core.Message) error {
		attempts.Add(1)
		return fmt.Errorf("transient failure %d", attempts.Load())
	})
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	defer sub.Unsubscribe()

	// A failing handler must not fail the send: retries are swallowed and the
	// message dropped after the third attempt.
	if err := f.Send(ctx, newEnvelope("msg_1", core.Party{SessionID: "ses_dst"})); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if n := attempts.Load(); n != maxHandlerRetries {
		t.Fatalf("attempts = %d, want %d", n, maxHandlerRetries)
	}
}

func TestReceiveSucceedsOnRetry(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newTestFabric(t, Config{})
	registerSession(t, f, "ses_dst", "agent-dst")

	var attempts atomic.Int32
	sub, err := f.Receive(ctx, "ses_dst", func(context.Context, *core.Message) error {
		if attempts.Add(1) < 2 {
			return errors.New("try again")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	defer sub.Unsubscribe()

	if err := f.Send(ctx, newEnvelope("msg_1", core.Party{SessionID: "ses_dst"})); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if n := attempts.Load(); n != 2 {
		t.Fatalf("attempts = %d, want 2 (failure then success)", n)
	}
}

func TestHeartbeatExtendsRegistration(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newTestFabric(t, Config{LeaseTTL: 10 * time.Second})
	registerSession(t, f, "ses_dst", "agent-dst")
	if err := f.Heartbeat(ctx, "ses_dst"); err != nil {
		t.Fatalf("Heartbeat: %v", err)
	}
	if err := f.Heartbeat(ctx, "ses_missing"); !errors.Is(err, ErrNoRoute) {
		t.Fatalf("Heartbeat missing: err = %v, want ErrNoRoute", err)
	}
}

func TestCloseUnsubscribesReceive(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f, err := New(Config{Transport: "memory", LeaseTTL: time.Minute}, newFakeStore())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	registerSession(t, f, "ses_dst", "agent-dst")
	var count atomic.Int32
	if _, err := f.Receive(ctx, "ses_dst", func(context.Context, *core.Message) error {
		count.Add(1)
		return nil
	}); err != nil {
		t.Fatalf("Receive: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := f.Send(ctx, newEnvelope("msg_1", core.Party{SessionID: "ses_dst"})); !errors.Is(err, ErrClosed) {
		t.Fatalf("Send after Close: err = %v, want ErrClosed", err)
	}
	if count.Load() != 0 {
		t.Fatalf("handler calls after Close = %d, want 0", count.Load())
	}
	// Close is idempotent.
	if err := f.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func TestFabricConcurrentSends(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newTestFabric(t, Config{})
	registerSession(t, f, "ses_dst", "agent-dst")

	var count atomic.Int32
	sub, err := f.Receive(ctx, "ses_dst", func(context.Context, *core.Message) error {
		count.Add(1)
		return nil
	})
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	defer sub.Unsubscribe()

	const n = 50
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			m := newEnvelope(fmt.Sprintf("msg_%d", i), core.Party{SessionID: "ses_dst"})
			if err := f.Send(ctx, m); err != nil {
				t.Errorf("Send %d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()
	if got := count.Load(); got != n {
		t.Fatalf("delivered %d, want %d", got, n)
	}
}

func TestFabricArgumentValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newTestFabric(t, Config{})

	if err := f.Send(ctx, nil); err == nil {
		t.Error("Send(nil): want error")
	}
	if err := f.Deliver(ctx, core.Party{SessionID: "ses_x"}, nil); err == nil {
		t.Error("Deliver(nil): want error")
	}
	if err := f.Publish(ctx, "", newEnvelope("msg_1", core.Party{AgentID: "a"})); err == nil {
		t.Error("Publish with empty subject: want error")
	}
	if err := f.Publish(ctx, "topic", nil); err == nil {
		t.Error("Publish(nil): want error")
	}
	if _, err := f.Receive(ctx, "", func(context.Context, *core.Message) error { return nil }); err == nil {
		t.Error("Receive with empty session: want error")
	}
	if _, err := f.Receive(ctx, "ses_x", nil); err == nil {
		t.Error("Receive(nil handler): want error")
	}
	if _, err := f.SubscribeBroadcast(ctx, "", func(context.Context, *core.Message) error { return nil }); err == nil {
		t.Error("SubscribeBroadcast with empty subject: want error")
	}
	if _, err := f.SubscribeBroadcast(ctx, "topic", nil); err == nil {
		t.Error("SubscribeBroadcast(nil handler): want error")
	}
	if err := f.Heartbeat(ctx, ""); err == nil {
		t.Error("Heartbeat with empty session: want error")
	}
}

func TestFabricClosedRejectsOperations(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f, err := New(Config{Transport: "memory"}, newFakeStore())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := f.Receive(ctx, "ses_x", func(context.Context, *core.Message) error { return nil }); !errors.Is(err, ErrClosed) {
		t.Errorf("Receive: err = %v, want ErrClosed", err)
	}
	if _, err := f.SubscribeBroadcast(ctx, "topic", func(context.Context, *core.Message) error { return nil }); !errors.Is(err, ErrClosed) {
		t.Errorf("SubscribeBroadcast: err = %v, want ErrClosed", err)
	}
	if err := f.Heartbeat(ctx, "ses_x"); !errors.Is(err, ErrClosed) {
		t.Errorf("Heartbeat: err = %v, want ErrClosed", err)
	}
	if err := f.Publish(ctx, "topic", newEnvelope("msg_1", core.Party{AgentID: "a"})); !errors.Is(err, ErrClosed) {
		t.Errorf("Publish: err = %v, want ErrClosed", err)
	}
}

func TestReceiveUnsubscribeRemovesTracking(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newTestFabric(t, Config{})
	impl := f.(*fabric)
	registerSession(t, f, "ses_dst", "agent-dst")
	sub, err := f.Receive(ctx, "ses_dst", func(context.Context, *core.Message) error { return nil })
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	impl.mu.Lock()
	n := len(impl.recv)
	impl.mu.Unlock()
	if n != 1 {
		t.Fatalf("tracked receive subscriptions = %d, want 1", n)
	}
	if err := sub.Unsubscribe(); err != nil {
		t.Fatalf("Unsubscribe: %v", err)
	}
	impl.mu.Lock()
	n = len(impl.recv)
	impl.mu.Unlock()
	if n != 0 {
		t.Fatalf("tracked receive subscriptions = %d after Unsubscribe, want 0", n)
	}
}

func TestUpdateSessionStatusUnsupportedRegistry(t *testing.T) {
	t.Parallel()
	if err := UpdateSessionStatus(context.Background(), stubRegistry{}, "ses_1", core.SessionIdle); err == nil {
		t.Fatal("UpdateSessionStatus: want error for unsupported registry")
	}
}

// stubRegistry is a Registry that only resolves; it is used to prove the
// status helper degrades politely.
type stubRegistry struct{}

func (stubRegistry) Register(context.Context, *core.Session, time.Duration) error { return nil }
func (stubRegistry) Heartbeat(context.Context, string, time.Duration) error       { return nil }
func (stubRegistry) Unregister(context.Context, string) error                     { return nil }
func (stubRegistry) Resolve(context.Context, core.Party) (core.Endpoint, *core.Session, error) {
	return core.Endpoint{}, nil, ErrNoRoute
}
func (stubRegistry) Sweep(context.Context, time.Time) ([]string, error) { return nil, nil }
func (stubRegistry) List(context.Context) ([]*core.Session, error)      { return nil, nil }
