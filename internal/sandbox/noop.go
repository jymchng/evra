package sandbox

import "context"

// Noop is an Executor that refuses every operation. It backs the "none"
// executor, where an agent may reason but must not touch the host.
type Noop struct{}

// Compile-time assertion that Noop satisfies Executor.
var _ Executor = (*Noop)(nil)

// NewNoop returns the denying executor.
func NewNoop() *Noop { return &Noop{} }

// Name identifies the backend.
func (n *Noop) Name() string { return "none" }

// Exec denies all command execution.
func (n *Noop) Exec(ctx context.Context, req ExecRequest) (*ExecResult, error) {
	return nil, ErrDenied
}

// WriteFile denies all writes.
func (n *Noop) WriteFile(ctx context.Context, relPath string, data []byte) error {
	return ErrDenied
}

// ReadFile denies all reads.
func (n *Noop) ReadFile(ctx context.Context, relPath string) ([]byte, error) {
	return nil, ErrDenied
}

// Close is a no-op.
func (n *Noop) Close() error { return nil }
