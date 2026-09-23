// Package ports — Notifier is a switchable feature (send a notification after a greeting is
// created) plus its Null Object, NoNotifier.
//
// CA-13: a use case may not carry a nullable Notifier and branch on it. The one flag read lives
// in the composition root, which hands over either a real Notifier or NoNotifier — every caller
// sees a Notifier and nothing else.
package ports

import "context"

// NotificationResult is a named record (CA-11): Notify never returns a bare bool, so "delivered"
// and "why" cannot be swapped past each other silently.
type NotificationResult struct {
	Delivered bool
	Detail    string
}

// Notifier is a port (CA-11: at most (T, error)).
type Notifier interface {
	Notify(ctx context.Context, greeting StoredGreeting) (NotificationResult, error)
}

// notConfiguredDetail is the flag-off detail text (CA-06: a package-level var must be a
// constant — this one is, so it is not a CA-06/CA-09 violation).
const notConfiguredDetail = "notifications disabled"

// NoNotifier is the flag-off Null Object: zero-size, implements Notifier, returns the EMPTY
// value instead of the caller branching on a nullable collaborator.
type NoNotifier struct{}

func (NoNotifier) Notify(_ context.Context, _ StoredGreeting) (NotificationResult, error) {
	return NotificationResult{Delivered: false, Detail: notConfiguredDetail}, nil
}
