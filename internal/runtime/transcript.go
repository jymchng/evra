package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/jymchng/onlybash/internal/model"
)

// TranscriptEntry is one record in the model-editable working memory. It
// carries enough metadata to replay a conversation (tool calls and their
// results) without the runtime depending on it for operational state.
type TranscriptEntry struct {
	Role       string           `json:"role"`
	Content    string           `json:"content,omitempty"`
	ToolCalls  []model.ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
	Name       string           `json:"name,omitempty"`
	Timestamp  time.Time        `json:"timestamp"`
}

// transcriptFile is the on-disk envelope. A bare JSON array is also accepted
// when loading, because the model may rewrite the file by hand.
type transcriptFile struct {
	Version int               `json:"version"`
	Entries []TranscriptEntry `json:"entries"`
}

const transcriptVersion = 1

// Transcript is a JSON-backed, concurrency-safe working-memory log. The model
// may append to it, replace it or prune it; the runtime never rebuilds
// operational state from it.
type Transcript struct {
	mu      sync.Mutex
	path    string
	entries []TranscriptEntry
}

// NewTranscript returns a transcript backed by path. An empty path keeps the
// transcript in memory only. Call Load to restore an existing file.
func NewTranscript(path string) *Transcript {
	return &Transcript{path: path}
}

// Path returns the backing file path (may be empty).
func (t *Transcript) Path() string { return t.path }

// Load reads the transcript from disk. A missing file leaves the transcript
// empty. A corrupt file is preserved as "<path>.bak" and the transcript starts
// empty, so a bad edit by the model cannot wedge the next run.
func (t *Transcript) Load() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.path == "" {
		return nil
	}
	data, err := os.ReadFile(t.path)
	if errors.Is(err, os.ErrNotExist) {
		t.entries = nil
		return nil
	}
	if err != nil {
		return fmt.Errorf("read transcript: %w", err)
	}
	entries, err := decodeTranscript(data)
	if err != nil {
		// Keep the damaged file for inspection and start clean.
		_ = os.WriteFile(t.path+".bak", data, 0o600)
		t.entries = nil
		return nil
	}
	t.entries = entries
	return nil
}

func decodeTranscript(data []byte) ([]TranscriptEntry, error) {
	var file transcriptFile
	if err := json.Unmarshal(data, &file); err == nil && file.Entries != nil {
		return file.Entries, nil
	}
	var arr []TranscriptEntry
	if err := json.Unmarshal(data, &arr); err != nil {
		return nil, err
	}
	return arr, nil
}

// Append adds an entry. A zero timestamp is stamped with the current UTC time.
// Append does not write to disk; call Save (or Replace) when persistence is
// wanted.
func (t *Transcript) Append(e TranscriptEntry) {
	if e.Timestamp.IsZero() {
		e.Timestamp = time.Now().UTC()
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.entries = append(t.entries, cloneEntry(e))
}

// Entries returns a copy of every entry.
func (t *Transcript) Entries() []TranscriptEntry {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]TranscriptEntry, len(t.entries))
	for i, e := range t.entries {
		out[i] = cloneEntry(e)
	}
	return out
}

// Len reports the number of entries.
func (t *Transcript) Len() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.entries)
}

// Replace swaps the whole working memory for entries (model rewrite) and
// persists the result.
func (t *Transcript) Replace(entries []TranscriptEntry) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	cloned := make([]TranscriptEntry, len(entries))
	for i, e := range entries {
		if e.Timestamp.IsZero() {
			e.Timestamp = time.Now().UTC()
		}
		cloned[i] = cloneEntry(e)
	}
	t.entries = cloned
	return t.saveLocked()
}

// Save writes the transcript atomically: encode to a temporary file in the
// same directory, fsync it, then rename it over the target.
func (t *Transcript) Save() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.saveLocked()
}

func (t *Transcript) saveLocked() error {
	if t.path == "" {
		return nil
	}
	dir := filepath.Dir(t.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create transcript dir: %w", err)
	}
	payload, err := t.marshalLocked()
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".transcript-*.tmp")
	if err != nil {
		return fmt.Errorf("create transcript temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(payload); err != nil {
		cleanup()
		return fmt.Errorf("write transcript: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync transcript: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("close transcript: %w", err)
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("chmod transcript: %w", err)
	}
	if err := os.Rename(tmpName, t.path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("rename transcript: %w", err)
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

func (t *Transcript) marshalLocked() ([]byte, error) {
	payload, err := json.MarshalIndent(transcriptFile{
		Version: transcriptVersion,
		Entries: t.entries,
	}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode transcript: %w", err)
	}
	return payload, nil
}

// Size reports the encoded size of the transcript in bytes.
func (t *Transcript) Size() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	payload, err := t.marshalLocked()
	if err != nil {
		return 0
	}
	return len(payload)
}

// Prune drops the oldest entries until the encoded transcript fits within
// maxBytes. If a single entry is still too large, its content is cut to the
// longest prefix that fits.
func (t *Transcript) Prune(maxBytes int) error {
	if maxBytes <= 0 {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.entries) == 0 {
		return nil
	}
	for len(t.entries) > 1 && t.sizeLocked() > maxBytes {
		t.entries = t.entries[1:]
	}
	if t.sizeLocked() <= maxBytes {
		return nil
	}
	// One entry remains and is too large. Find the byte prefix that fits.
	last := &t.entries[len(t.entries)-1]
	lo, hi := 0, len(last.Content)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		last.Content = truncateBytes(last.Content, mid)
		if t.sizeLocked() <= maxBytes {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	last.Content = truncateBytes(last.Content, lo)
	return nil
}

func (t *Transcript) sizeLocked() int {
	payload, err := t.marshalLocked()
	if err != nil {
		return 0
	}
	return len(payload)
}

// truncateBytes returns at most n bytes of s without splitting a UTF-8 rune.
func truncateBytes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	for n > 0 && n < len(s) && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}

func cloneEntry(e TranscriptEntry) TranscriptEntry {
	if e.ToolCalls != nil {
		calls := make([]model.ToolCall, len(e.ToolCalls))
		copy(calls, e.ToolCalls)
		e.ToolCalls = calls
	}
	return e
}
