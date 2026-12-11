// Package store defines the persistence contracts for OnlyBash and provides
// in-memory and PostgreSQL implementations.
//
// The Store interface is split into focused sub-interfaces (agents, sessions,
// tasks, events, artifacts, checkpoints, approvals, idempotency) so callers can
// depend on exactly what they need.
//
// Implementations must be safe for concurrent use. Compare-and-swap semantics
// on tasks (CompareAndSwapTask) and atomic idempotency claims are relied upon by
// the fabric and runtime to keep at-least-once delivery safe.
package store
