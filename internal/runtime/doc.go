// Package runtime implements the Freehand execution loop.
//
// The harness is deliberately minimal: a short system prompt, one
// general-purpose Bash tool (plus file and memory tools), an editable
// transcript, a resource meter and a checkpointed workspace. It states the
// environment and the constraints and leaves strategy to the model.
package runtime
