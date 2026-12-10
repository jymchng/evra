// Package sandbox provides execution isolation for model-authored commands.
//
// The model may run arbitrary shell commands; the executor decides where the
// blast radius ends. Three backends are provided: a local process executor
// confined to a workspace directory, a Docker executor with CPU, memory, PID and
// network limits, and a no-op executor that denies everything.
package sandbox
