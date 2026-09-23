// Package ports declares every port (ring 2) the use cases speak through. A port owns every
// record that crosses it (CA-04, CA-11) — never a bare tuple, never more than one non-error
// result.
package ports

import (
	"context"

	"example.com/app/internal/domain/entities"
)

// StoredGreeting is the record GreetingStore.Save returns — not the domain entities.Greeting
// (a use case returns port records/DTOs to its caller, never leaks the entity across a boundary
// it does not own).
type StoredGreeting struct {
	ID      string
	Name    string
	Message string
}

// GreetingStore is a port (CA-11 Go form: every method returns at most (T, error) — never two
// non-error results).
type GreetingStore interface {
	Save(ctx context.Context, greeting entities.Greeting) (StoredGreeting, error)
	Get(ctx context.Context, id string) (StoredGreeting, error)
}
