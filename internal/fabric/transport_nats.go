package fabric

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/jymchng/evra/internal/core"
)

const (
	// natsDialTimeout bounds the constructor's dial so an unreachable server
	// fails fast with a clear error instead of hanging.
	natsDialTimeout = 2 * time.Second
	// natsOpTimeout bounds individual request/reply operations.
	natsOpTimeout = 5 * time.Second
	// natsStreamName is the JetStream stream holding durable fabric messages.
	natsStreamName = "EVRA_FABRIC"
	// natsInboxPrefix matches every session inbox subject.
	natsInboxPrefix = "agent.session."
	// natsConsumerAckWait is how long the server waits for an ack before
	// redelivery; the fabric handler itself retries in-process first.
	natsConsumerAckWait = 30 * time.Second
)

// natsTransport is a Transport backed by a NATS connection.
//
// Durable messages (delivery.mode "durable") go through JetStream: they are
// published into a work-queue stream and consumed with an explicit-ack pull
// consumer. Everything else uses core NATS pub/sub, which is at-most-once.
type natsTransport struct {
	conn      *nats.Conn
	js        jetstream.JetStream
	machineID string

	mu     sync.Mutex
	subs   map[*natsSubscription]struct{}
	closed bool
}

// NewNATSTransport dials url and returns a NATS-backed Transport. It fails
// fast (bounded dial timeout, then a flush) with a clear error if the server
// is unreachable or refuses the connection.
func NewNATSTransport(url, machineID string) (Transport, error) {
	if strings.TrimSpace(url) == "" {
		url = nats.DefaultURL
	}
	conn, err := nats.Connect(url,
		nats.Name("evra-fabric/"+machineID),
		nats.Timeout(natsDialTimeout),
		nats.MaxReconnects(-1),
		nats.ReconnectWait(250*time.Millisecond),
	)
	if err != nil {
		return nil, fmt.Errorf("fabric: nats connect %q: %w", url, err)
	}
	if err := conn.FlushTimeout(natsDialTimeout); err != nil {
		conn.Close()
		return nil, fmt.Errorf("fabric: nats server %q did not respond: %w", url, err)
	}

	t := &natsTransport{
		conn:      conn,
		machineID: machineID,
		subs:      make(map[*natsSubscription]struct{}),
	}

	// JetStream is optional for best-effort-only users, but a server that
	// advertises it should also let us create the stream.
	js, err := jetstream.New(conn)
	if err == nil {
		t.js = js
		if err := t.ensureStream(context.Background()); err != nil {
			// Keep the transport usable for core NATS; durable publishes
			// surface the underlying error.
			t.js = nil
		}
	}
	return t, nil
}

// ensureStream creates the durable work-queue stream if it is missing.
func (t *natsTransport) ensureStream(ctx context.Context) error {
	if t.js == nil {
		return errors.New("fabric: jetstream unavailable")
	}
	_, err := t.js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:        natsStreamName,
		Description: "EVRA distributed agent session fabric",
		Subjects:    []string{natsInboxPrefix + ">"},
		Retention:   jetstream.WorkQueuePolicy,
		Discard:     jetstream.DiscardOld,
		MaxAge:      24 * time.Hour,
		MaxMsgs:     1_000_000,
		Duplicates:  5 * time.Minute,
		Storage:     jetstream.FileStorage,
	})
	if err != nil {
		return fmt.Errorf("fabric: ensure nats stream: %w", err)
	}
	return nil
}

// Name identifies the transport.
func (t *natsTransport) Name() string { return "nats" }

// Publish routes m to the endpoint subject. Durable messages require
// JetStream and are acknowledged before Publish returns.
func (t *natsTransport) Publish(ctx context.Context, e core.Endpoint, m *core.Message) error {
	if m == nil {
		return errors.New("fabric: nats transport: nil message")
	}
	if err := ctxErr(ctx); err != nil {
		return err
	}
	subject := endpointSubject(e)
	if subject == "" {
		return errors.New("fabric: nats transport: endpoint subject is required")
	}
	data, err := m.Marshal()
	if err != nil {
		return fmt.Errorf("fabric: nats transport: marshal message: %w", err)
	}

	if m.Delivery.Mode == core.DeliveryDurable {
		if t.js == nil {
			return errors.New("fabric: nats transport: durable delivery requires jetstream")
		}
		if err := t.ensureStream(ctx); err != nil {
			return err
		}
		if _, err := t.js.Publish(ctx, subject, data, jetstream.WithMsgID(m.MessageID)); err != nil {
			return fmt.Errorf("fabric: nats publish durable %q: %w", subject, err)
		}
		return nil
	}

	if err := t.conn.Publish(subject, data); err != nil {
		return fmt.Errorf("fabric: nats publish %q: %w", subject, err)
	}
	return nil
}

// Subscribe registers h on the endpoint subject. Exact and wildcard subjects
// are supported. A handler context derived from ctx controls Unsubscribe and
// Close, not individual handler invocation.
func (t *natsTransport) Subscribe(ctx context.Context, e core.Endpoint, h Handler) (Subscription, error) {
	if h == nil {
		return nil, errors.New("fabric: nats transport: nil handler")
	}
	if err := ctxErr(ctx); err != nil {
		return nil, err
	}
	subject := endpointSubject(e)
	if subject == "" {
		return nil, errors.New("fabric: nats transport: subject is required")
	}

	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil, ErrClosed
	}
	t.mu.Unlock()

	sub := &natsSubscription{t: t, subject: subject, stop: make(chan struct{})}

	// Decide durable vs best-effort from the subject shape. Broadcast
	// subjects use core NATS; session inboxes support durable delivery.
	if strings.HasPrefix(subject, natsInboxPrefix) {
		cons, err := t.consumeDurable(ctx, subject, h)
		if err == nil {
			sub.consume = cons
			t.track(sub)
			go sub.stopOnCancel(ctx)
			return sub, nil
		}
		if !errors.Is(err, errJetStreamUnavailable) {
			return nil, err
		}
	}

	nsub, err := t.conn.Subscribe(subject, func(msg *nats.Msg) {
		incoming, err := core.UnmarshalMessage(msg.Data)
		if err != nil {
			return
		}
		_ = h(context.Background(), incoming)
	})
	if err != nil {
		return nil, fmt.Errorf("fabric: nats subscribe %q: %w", subject, err)
	}
	sub.core = nsub
	t.track(sub)
	go sub.stopOnCancel(ctx)
	return sub, nil
}

var errJetStreamUnavailable = errors.New("fabric: jetstream unavailable")

// consumeDurable creates a work-queue pull consumer keyed by subject and
// starts a Consume loop with explicit ack.
func (t *natsTransport) consumeDurable(ctx context.Context, subject string, h Handler) (jetstream.ConsumeContext, error) {
	if t.js == nil {
		return nil, errJetStreamUnavailable
	}
	cctx, cancel := context.WithTimeout(ctx, natsOpTimeout)
	defer cancel()
	if err := t.ensureStream(cctx); err != nil {
		if errors.Is(err, jetstream.ErrStreamNotFound) {
			return nil, errJetStreamUnavailable
		}
		// A transient error should not silently downgrade durability.
		return nil, err
	}

	name := consumerName(subject)
	consumer, err := t.js.CreateOrUpdateConsumer(cctx, natsStreamName, jetstream.ConsumerConfig{
		Name:          name,
		Durable:       name,
		AckPolicy:     jetstream.AckExplicitPolicy,
		DeliverPolicy: jetstream.DeliverAllPolicy,
		FilterSubject: subject,
		AckWait:       natsConsumerAckWait,
		MaxDeliver:    -1,
		MaxAckPending: 1024,
	})
	if err != nil {
		return nil, fmt.Errorf("fabric: nats durable consumer %q: %w", subject, err)
	}

	cc, err := consumer.Consume(func(msg jetstream.Msg) {
		incoming, err := core.UnmarshalMessage(msg.Data())
		if err != nil {
			_ = msg.Term()
			return
		}
		if err := h(context.Background(), incoming); err != nil {
			// Retry is owned by the handler wrapper; remaining failures are
			// terminated so the work queue does not poison-pill.
			_ = msg.Term()
			return
		}
		_ = msg.Ack()
	})
	if err != nil {
		return nil, fmt.Errorf("fabric: nats consume %q: %w", subject, err)
	}
	return cc, nil
}

func (t *natsTransport) track(s *natsSubscription) {
	t.mu.Lock()
	t.subs[s] = struct{}{}
	t.mu.Unlock()
}

func (t *natsTransport) untrack(s *natsSubscription) {
	t.mu.Lock()
	delete(t.subs, s)
	t.mu.Unlock()
}

// Close stops all subscriptions and closes the connection.
func (t *natsTransport) Close() error {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil
	}
	t.closed = true
	subs := make([]*natsSubscription, 0, len(t.subs))
	for s := range t.subs {
		subs = append(subs, s)
	}
	t.subs = make(map[*natsSubscription]struct{})
	t.mu.Unlock()

	for _, s := range subs {
		_ = s.Unsubscribe()
	}
	if t.conn != nil {
		if err := t.conn.FlushTimeout(natsDialTimeout); err != nil && !errors.Is(err, nats.ErrConnectionClosed) {
			t.conn.Close()
			return fmt.Errorf("fabric: nats close: %w", err)
		}
		t.conn.Close()
	}
	return nil
}

// natsSubscription is one NATS handler registration.
type natsSubscription struct {
	t       *natsTransport
	subject string
	core    *nats.Subscription
	consume jetstream.ConsumeContext
	stop    chan struct{}
	once    sync.Once
}

// Unsubscribe drains the registration. It is safe to call multiple times.
func (s *natsSubscription) Unsubscribe() error {
	s.shutdown()
	s.t.untrack(s)
	if s.consume != nil {
		s.consume.Stop()
	}
	if s.core != nil {
		if err := s.core.Unsubscribe(); err != nil && !errors.Is(err, nats.ErrBadSubscription) {
			return fmt.Errorf("fabric: nats unsubscribe %q: %w", s.subject, err)
		}
	}
	return nil
}

func (s *natsSubscription) shutdown() {
	s.once.Do(func() { close(s.stop) })
}

func (s *natsSubscription) stopOnCancel(ctx context.Context) {
	if ctx.Done() == nil {
		return
	}
	select {
	case <-ctx.Done():
		_ = s.Unsubscribe()
	case <-s.stop:
	}
}

// consumerName derives a stable consumer name for a subject. Consumer names
// may not contain dots, so they are encoded away.
func consumerName(subject string) string {
	var b strings.Builder
	b.WriteString("evra_")
	for _, r := range subject {
		switch r {
		case '.':
			b.WriteByte('_')
		case '>', '*', ' ', '/', '\\':
			b.WriteByte('x')
		default:
			b.WriteRune(r)
		}
	}
	name := b.String()
	if len(name) > 240 {
		name = name[:240]
	}
	return name
}

var _ Transport = (*natsTransport)(nil)
var _ Subscription = (*natsSubscription)(nil)
