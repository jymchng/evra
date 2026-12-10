// Package core defines the shared domain model of EVRA.
//
// It contains the agent, session, task, artifact, checkpoint and approval
// types; the task state machine (TaskState.TransitionTo); the Agent Message
// Protocol (AMP) envelope used by the session fabric; and identifier
// generation.
//
// The package has no dependencies outside the standard library and is imported
// by every other EVRA package. Treat it as a stable contract: changes here
// ripple through the API, fabric, runtime and store.
package core
