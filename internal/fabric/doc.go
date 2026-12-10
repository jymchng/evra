// Package fabric implements the Distributed Agent Session Fabric (DASF).
//
// The fabric is location-transparent: callers address agents or sessions, and
// the registry resolves the best live endpoint before a transport publishes the
// message. Delivery is at-least-once; handlers deduplicate via idempotency keys.
//
// Two transports ship with the package: an in-process transport for tests and
// single-process deployments, and NATS JetStream for durable cross-machine
// messaging.
package fabric
