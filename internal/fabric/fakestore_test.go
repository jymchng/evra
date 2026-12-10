package fabric

import (
	"context"
	"sync"
	"time"

	"github.com/jymchng/evra/internal/core"
	"github.com/jymchng/evra/internal/store"
)

// fakeStore implements the parts of store.Store the fabric uses: sessions,
// leases and idempotency. Unused methods are satisfied by the embedded nil
// interface and panic if called; tests only exercise the implemented subset.
//
// It exists so this package's tests are independent of the store workstream,
// and remains useful because it lets tests pin a clock.
type fakeStore struct {
	store.Store

	mu        sync.Mutex
	sessions  map[string]*core.Session
	versions  map[string]int64
	idem      map[string]time.Time
	now       func() time.Time
	opCounter int
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		sessions: make(map[string]*core.Session),
		versions: make(map[string]int64),
		idem:     make(map[string]time.Time),
		now:      time.Now,
	}
}

// nowLocked returns the store's current time, honouring a test-pinned clock.
// The caller holds s.mu.
func (s *fakeStore) nowLocked() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *fakeStore) countCalls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.opCounter
}

func (s *fakeStore) CreateSession(_ context.Context, sess *core.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sessions[sess.ID]; ok {
		return store.ErrConflict
	}
	s.sessions[sess.ID] = copySession(sess)
	s.versions[sess.ID] = sess.Version
	s.opCounter++
	return nil
}

func (s *fakeStore) GetSession(_ context.Context, id string) (*core.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	cp := copySession(sess)
	cp.Version = s.versions[id]
	return cp, nil
}

func (s *fakeStore) UpdateSession(_ context.Context, sess *core.Session, expectedVersion int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sessions[sess.ID]; !ok {
		return store.ErrNotFound
	}
	if s.versions[sess.ID] != expectedVersion {
		return store.ErrConflict
	}
	cp := copySession(sess)
	cp.Version = expectedVersion + 1
	s.sessions[sess.ID] = cp
	s.versions[sess.ID] = expectedVersion + 1
	s.opCounter++
	return nil
}

func (s *fakeStore) HeartbeatSession(_ context.Context, id string, at time.Time, ttl time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok {
		return store.ErrNotFound
	}
	sess.HeartbeatAt = at
	sess.LeaseExpiry = at.Add(ttl)
	sess.UpdatedAt = at
	s.versions[id]++
	s.opCounter++
	return nil
}

func (s *fakeStore) DeleteSession(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sessions[id]; !ok {
		return store.ErrNotFound
	}
	delete(s.sessions, id)
	delete(s.versions, id)
	s.opCounter++
	return nil
}

func (s *fakeStore) ListSessions(_ context.Context, f store.SessionFilter) ([]*core.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowLocked()
	out := make([]*core.Session, 0, len(s.sessions))
	for id, sess := range s.sessions {
		if f.AgentID != "" && sess.AgentID != f.AgentID {
			continue
		}
		if f.MachineID != "" && sess.MachineID != f.MachineID {
			continue
		}
		if f.Status != "" && sess.Status != f.Status {
			continue
		}
		if f.AliveOnly && !sess.IsAlive(now) {
			continue
		}
		cp := copySession(sess)
		cp.Version = s.versions[id]
		out = append(out, cp)
	}
	return out, nil
}

func (s *fakeStore) ExpireSessions(_ context.Context, now time.Time) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var expired []string
	for id, sess := range s.sessions {
		if sess.Status == core.SessionOffline {
			continue
		}
		if !sess.LeaseExpiry.IsZero() && sess.LeaseExpiry.Before(now) {
			sess.Status = core.SessionOffline
			s.versions[id]++
			expired = append(expired, id)
		}
	}
	return expired, nil
}

func (s *fakeStore) ClaimIdempotency(_ context.Context, key string, ttl time.Duration) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowLocked()
	if exp, ok := s.idem[key]; ok && now.Before(exp) {
		return false, nil
	}
	s.idem[key] = now.Add(ttl)
	s.opCounter++
	return true, nil
}

// setSession seeds a session row directly, bypassing the registry.
func (s *fakeStore) setSession(sess *core.Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[sess.ID] = copySession(sess)
	if s.versions[sess.ID] == 0 {
		s.versions[sess.ID] = 1
	}
}

func copySession(s *core.Session) *core.Session {
	if s == nil {
		return nil
	}
	cp := *s
	if s.Capabilities != nil {
		cp.Capabilities = append([]string(nil), s.Capabilities...)
	}
	return &cp
}

var _ store.Store = (*fakeStore)(nil)
