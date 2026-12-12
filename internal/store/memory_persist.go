package store

// A Memory store that outlives its process. The per-user daemon is restarted
// to apply settings (`onlybash restart`), on `onlybash update` and when it
// exits idle; without this every session, with its agent (provider and
// model) and its tasks, was lost then, and `onlybash --resume` answered 404.
// The store is saved as JSON when it has changed (StartAutosave) and on
// Close, and read back by OpenMemoryFile. Transcripts already live on disk
// under ~/.onlybash/sessions; this keeps the records that point at them.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/jymchng/onlybash/internal/core"
)

const snapshotVersion = 1

// memorySnapshot is the saved form of a Memory store.
type memorySnapshot struct {
	Version     int                `json:"version"`
	SavedAt     time.Time          `json:"saved_at"`
	Agents      []*core.Agent      `json:"agents"`
	Sessions    []*core.Session    `json:"sessions"`
	Tasks       []*core.Task       `json:"tasks"`
	Events      []*core.Event      `json:"events"`
	EventSeq    map[string]int64   `json:"event_seq"`
	Artifacts   []*core.Artifact   `json:"artifacts"`
	Checkpoints []*core.Checkpoint `json:"checkpoints"`
}

// interruptedError is the error of a task that was running when the daemon
// stopped.
const interruptedError = "the daemon stopped while this task ran (restart, update or idle exit); its conversation is kept: resume it to continue"

// OpenMemoryFile returns a Memory store saved to path, restored from it when
// the file exists. Tasks that were still running are marked failed (they
// cannot continue in a new process) and their sessions stopped, so they can
// be resumed. A damaged file is moved aside and an empty store returned.
func OpenMemoryFile(path string) (*Memory, error) {
	m := NewMemory()
	m.path = path
	m.saved = m.fingerprintLocked() // nothing to save until something changes
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	var snap memorySnapshot
	if err := json.Unmarshal(data, &snap); err != nil || snap.Version != snapshotVersion {
		aside := path + ".bad-" + time.Now().UTC().Format("20060102T150405")
		_ = os.Rename(path, aside)
		if err == nil {
			err = fmt.Errorf("version %d", snap.Version)
		}
		return m, fmt.Errorf("session state %s unreadable (%v); moved to %s, starting empty", path, err, aside)
	}
	m.restore(&snap)
	return m, nil
}

func (m *Memory) restore(snap *memorySnapshot) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	for _, a := range snap.Agents {
		m.agents[a.ID] = a
	}
	for _, t := range snap.Tasks {
		if !t.State.Terminal() {
			if next, err := t.State.TransitionTo(core.TaskFailed); err == nil {
				t.State = next
				t.Error = interruptedError
				t.FinishedAt = &now
				t.Version++
			}
		}
		m.tasks[t.ID] = t
	}
	for _, s := range snap.Sessions {
		switch s.Status {
		case core.SessionStarting, core.SessionRunning, core.SessionBusy, core.SessionStopping, core.SessionPaused:
			s.Status = core.SessionStopped
			s.Version++
		}
		m.sessions[s.ID] = s
	}
	m.events = snap.Events
	for k, v := range snap.EventSeq {
		m.eventSeq[k] = v
	}
	for _, a := range snap.Artifacts {
		m.artifacts[a.ID] = a
	}
	for _, c := range snap.Checkpoints {
		m.checkpoints[c.ID] = c
	}
	m.saved = m.fingerprintLocked()
}

// fingerprintLocked changes whenever a record is added or updated (every
// update bumps a Version or appends an event). Hold mu.
func (m *Memory) fingerprintLocked() string {
	var tv, sv, av int64
	for _, t := range m.tasks {
		tv += t.Version
	}
	for _, s := range m.sessions {
		sv += s.Version
	}
	for _, a := range m.agents {
		av += a.Version
	}
	return fmt.Sprintf("%d/%d/%d/%d/%d/%d/%d/%d/%d", len(m.agents), len(m.sessions), len(m.tasks), len(m.events), len(m.artifacts), len(m.checkpoints), tv, sv, av)
}

// Save writes the store to its file if it changed since the last save. A
// store without a file does nothing.
func (m *Memory) Save() error {
	if m.path == "" {
		return nil
	}
	m.save.Lock()
	defer m.save.Unlock()
	m.mu.RLock()
	print := m.fingerprintLocked()
	if print == m.saved {
		m.mu.RUnlock()
		return nil
	}
	terminal := make(map[string]bool, len(m.tasks))
	snap := memorySnapshot{Version: snapshotVersion, SavedAt: time.Now().UTC(), EventSeq: make(map[string]int64, len(m.eventSeq))}
	for _, a := range m.agents {
		snap.Agents = append(snap.Agents, a)
	}
	for _, s := range m.sessions {
		snap.Sessions = append(snap.Sessions, s)
	}
	for _, t := range m.tasks {
		snap.Tasks = append(snap.Tasks, t)
		terminal[t.ID] = t.State.Terminal()
	}
	for _, e := range m.events {
		// A finished task's streamed text is in its result; the deltas
		// only drew the live answer.
		if e.Type == "model.delta" && terminal[e.TaskID] {
			continue
		}
		snap.Events = append(snap.Events, e)
	}
	for k, v := range m.eventSeq {
		snap.EventSeq[k] = v
	}
	for _, a := range m.artifacts {
		snap.Artifacts = append(snap.Artifacts, a)
	}
	for _, c := range m.checkpoints {
		snap.Checkpoints = append(snap.Checkpoints, c)
	}
	data, err := json.Marshal(snap)
	m.mu.RUnlock()
	if err != nil {
		return err
	}
	if err := writeFileAtomic(m.path, data); err != nil {
		return err
	}
	m.mu.Lock()
	m.saved = print
	m.mu.Unlock()
	return nil
}

// StartAutosave saves the store every interval while it changes, until ctx
// ends. Errors go to report (nil ignores them).
func (m *Memory) StartAutosave(ctx context.Context, interval time.Duration, report func(error)) {
	if m.path == "" {
		return
	}
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if err := m.Save(); err != nil && report != nil {
					report(err)
				}
			}
		}
	}()
}

func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".state-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
