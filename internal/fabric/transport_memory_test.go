package fabric

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jymchng/onlybash/internal/core"
)

func testMessage(id string) *core.Message {
	return &core.Message{
		ProtocolVersion: core.ProtocolVersion,
		MessageID:       id,
		Source:          core.Party{SessionID: "ses_src"},
		Destination:     core.Party{SessionID: "ses_dst"},
		Type:            core.MsgTaskSubmit,
		Delivery:        core.Delivery{Mode: core.DeliveryBestEffort},
		Timestamp:       time.Now().UTC(),
	}
}

func TestMemoryTransportPublishSubscribe(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tr := NewMemoryTransport()
	defer tr.Close()

	var got []*core.Message
	var mu sync.Mutex
	sub, err := tr.Subscribe(ctx, core.Endpoint{Subject: core.SubjectFor("ses_1")}, func(_ context.Context, m *core.Message) error {
		mu.Lock()
		got = append(got, m)
		mu.Unlock()
		return nil
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer sub.Unsubscribe()

	if err := tr.Publish(ctx, core.Endpoint{Subject: core.SubjectFor("ses_1")}, testMessage("m1")); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 || got[0].MessageID != "m1" {
		t.Fatalf("got %v, want one m1", got)
	}
}

func TestMemoryTransportSynchronousByDefault(t *testing.T) {
	t.Parallel()
	tr := NewMemoryTransport()
	defer tr.Close()
	var count atomic.Int32
	if _, err := tr.Subscribe(context.Background(), core.Endpoint{Subject: "jobs"}, func(context.Context, *core.Message) error {
		count.Add(1)
		return nil
	}); err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	if err := tr.Publish(context.Background(), core.Endpoint{Subject: "jobs"}, testMessage("m1")); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	// No waiting: the handler already ran in the publisher goroutine.
	if n := count.Load(); n != 1 {
		t.Fatalf("handler calls = %d, want 1 synchronously", n)
	}
}

func TestMemoryTransportNonMatchingSubject(t *testing.T) {
	t.Parallel()
	tr := NewMemoryTransport()
	defer tr.Close()
	var count atomic.Int32
	if _, err := tr.Subscribe(context.Background(), core.Endpoint{Subject: "agent.task.completed"}, func(context.Context, *core.Message) error {
		count.Add(1)
		return nil
	}); err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	if err := tr.Publish(context.Background(), core.Endpoint{Subject: "agent.task.failed"}, testMessage("m1")); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if n := count.Load(); n != 0 {
		t.Fatalf("handler calls = %d, want 0", n)
	}
}

func TestMemoryTransportWildcardBroadcast(t *testing.T) {
	t.Parallel()
	tr := NewMemoryTransport()
	defer tr.Close()
	var exact, star, gt atomic.Int32

	subs := []struct {
		subject string
		ctr     *atomic.Int32
	}{
		{"agent.task.completed", &exact},
		{"agent.task.*", &star},
		{"agent.>", &gt},
	}
	for _, s := range subs {
		ctr := s.ctr
		sub, err := tr.Subscribe(context.Background(), core.Endpoint{Subject: s.subject}, func(context.Context, *core.Message) error {
			ctr.Add(1)
			return nil
		})
		if err != nil {
			t.Fatalf("Subscribe %q: %v", s.subject, err)
		}
		defer sub.Unsubscribe()
	}

	if err := tr.Publish(context.Background(), core.Endpoint{Subject: "agent.task.completed"}, testMessage("m1")); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if exact.Load() != 1 || star.Load() != 1 || gt.Load() != 1 {
		t.Fatalf("counts exact=%d star=%d gt=%d, want all 1", exact.Load(), star.Load(), gt.Load())
	}
}

func TestMemoryTransportUnsubscribe(t *testing.T) {
	t.Parallel()
	tr := NewMemoryTransport()
	defer tr.Close()
	var count atomic.Int32
	sub, err := tr.Subscribe(context.Background(), core.Endpoint{Subject: "jobs"}, func(context.Context, *core.Message) error {
		count.Add(1)
		return nil
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	if err := sub.Unsubscribe(); err != nil {
		t.Fatalf("Unsubscribe: %v", err)
	}
	if err := tr.Publish(context.Background(), core.Endpoint{Subject: "jobs"}, testMessage("m1")); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if n := count.Load(); n != 0 {
		t.Fatalf("handler calls = %d after unsubscribe, want 0", n)
	}
	// Unsubscribing twice is harmless.
	if err := sub.Unsubscribe(); err != nil {
		t.Fatalf("second Unsubscribe: %v", err)
	}
}

func TestMemoryTransportQueueFull(t *testing.T) {
	t.Parallel()
	// One slot, saturated: the second publish must report ErrQueueFull rather
	// than block.
	tr := NewMemoryTransport(MaxQueue(1))
	defer tr.Close()

	block := make(chan struct{})
	started := make(chan struct{}, 1)
	if _, err := tr.Subscribe(context.Background(), core.Endpoint{Subject: "jobs"}, func(context.Context, *core.Message) error {
		select {
		case started <- struct{}{}:
		default:
		}
		<-block
		return nil
	}); err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- tr.Publish(context.Background(), core.Endpoint{Subject: "jobs"}, testMessage("m1"))
	}()
	<-started // first handler is now holding the single slot

	if err := tr.Publish(context.Background(), core.Endpoint{Subject: "jobs"}, testMessage("m2")); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("second Publish: err = %v, want ErrQueueFull", err)
	}
	close(block)
	if err := <-done; err != nil {
		t.Fatalf("first Publish: %v", err)
	}
}

func TestMemoryTransportQueueFullAsync(t *testing.T) {
	t.Parallel()
	tr := NewMemoryTransport(MaxQueue(1), Async(true))
	defer tr.Close()

	block := make(chan struct{})
	started := make(chan struct{}, 1)
	sub, err := tr.Subscribe(context.Background(), core.Endpoint{Subject: "jobs"}, func(context.Context, *core.Message) error {
		select {
		case started <- struct{}{}:
		default:
		}
		<-block
		return nil
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer sub.Unsubscribe()

	ctx := context.Background()
	if err := tr.Publish(ctx, core.Endpoint{Subject: "jobs"}, testMessage("m1")); err != nil {
		t.Fatalf("Publish m1: %v", err)
	}
	<-started // worker is busy, queue still has room for exactly one
	if err := tr.Publish(ctx, core.Endpoint{Subject: "jobs"}, testMessage("m2")); err != nil {
		t.Fatalf("Publish m2: %v", err)
	}
	if err := tr.Publish(ctx, core.Endpoint{Subject: "jobs"}, testMessage("m3")); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("Publish m3: err = %v, want ErrQueueFull", err)
	}
	close(block)
}

func TestMemoryTransportAsyncDrains(t *testing.T) {
	t.Parallel()
	tr := NewMemoryTransport(Async(true))
	defer tr.Close()

	got := make(chan string, 4)
	sub, err := tr.Subscribe(context.Background(), core.Endpoint{Subject: "jobs"}, func(_ context.Context, m *core.Message) error {
		got <- m.MessageID
		return nil
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer sub.Unsubscribe()

	for _, id := range []string{"m1", "m2"} {
		if err := tr.Publish(context.Background(), core.Endpoint{Subject: "jobs"}, testMessage(id)); err != nil {
			t.Fatalf("Publish %s: %v", id, err)
		}
	}
	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		select {
		case id := <-got:
			seen[id] = true
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for async delivery; got %v", seen)
		}
	}
	if !seen["m1"] || !seen["m2"] {
		t.Fatalf("seen = %v, want m1 and m2", seen)
	}
}

func TestMemoryTransportHandlerErrorReturned(t *testing.T) {
	t.Parallel()
	tr := NewMemoryTransport()
	defer tr.Close()
	wantErr := errors.New("boom")
	if _, err := tr.Subscribe(context.Background(), core.Endpoint{Subject: "jobs"}, func(context.Context, *core.Message) error {
		return wantErr
	}); err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	if err := tr.Publish(context.Background(), core.Endpoint{Subject: "jobs"}, testMessage("m1")); !errors.Is(err, wantErr) {
		t.Fatalf("Publish: err = %v, want boom", err)
	}
}

func TestMemoryTransportContextCancelUnsubscribes(t *testing.T) {
	t.Parallel()
	tr := NewMemoryTransport().(*memoryTransport)
	defer tr.Close()
	ctx, cancel := context.WithCancel(context.Background())
	var count atomic.Int32
	if _, err := tr.Subscribe(ctx, core.Endpoint{Subject: "jobs"}, func(context.Context, *core.Message) error {
		count.Add(1)
		return nil
	}); err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	cancel()
	// Give the cancel watcher a moment to unsubscribe.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tr.mu.RLock()
		n := len(tr.subs)
		tr.mu.RUnlock()
		if n == 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := tr.Publish(context.Background(), core.Endpoint{Subject: "jobs"}, testMessage("m1")); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if n := count.Load(); n != 0 {
		t.Fatalf("handler calls = %d after context cancel, want 0", n)
	}
}

func TestMemoryTransportClosed(t *testing.T) {
	t.Parallel()
	tr := NewMemoryTransport()
	if err := tr.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := tr.Publish(context.Background(), core.Endpoint{Subject: "jobs"}, testMessage("m1")); !errors.Is(err, ErrClosed) {
		t.Fatalf("Publish after Close: err = %v, want ErrClosed", err)
	}
	if _, err := tr.Subscribe(context.Background(), core.Endpoint{Subject: "jobs"}, func(context.Context, *core.Message) error { return nil }); !errors.Is(err, ErrClosed) {
		t.Fatalf("Subscribe after Close: err = %v, want ErrClosed", err)
	}
	if err := tr.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func TestMemoryTransportName(t *testing.T) {
	t.Parallel()
	if got := NewMemoryTransport().Name(); got != "memory" {
		t.Fatalf("Name = %q, want memory", got)
	}
}
