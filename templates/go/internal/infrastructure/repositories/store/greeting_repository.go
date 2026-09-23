// Package store implements GreetingStore (ring 3) over InMemoryStoreProvider. Imports no
// settings and no third-party driver directly (CA-07) — everything it needs came in through the
// provider.
package store

import (
	"context"
	"fmt"

	"example.com/app/internal/domain/entities"
	provstore "example.com/app/internal/infrastructure/providers/store"
	"example.com/app/internal/usecases/ports"
)

// GreetingRepository implements ports.GreetingStore.
type GreetingRepository struct {
	store *provstore.InMemoryStoreProvider
}

// NewGreetingRepository is the constructor (CA-05): takes the provider, constructs nothing.
func NewGreetingRepository(store *provstore.InMemoryStoreProvider) *GreetingRepository {
	return &GreetingRepository{store: store}
}

func (r *GreetingRepository) Save(_ context.Context, greeting entities.Greeting) (ports.StoredGreeting, error) {
	if err := r.store.Insert(greeting.ID, greeting.Name, greeting.Message); err != nil {
		return ports.StoredGreeting{}, err
	}
	return ports.StoredGreeting{ID: greeting.ID, Name: greeting.Name, Message: greeting.Message}, nil
}

func (r *GreetingRepository) Get(_ context.Context, id string) (ports.StoredGreeting, error) {
	row, ok := r.store.Fetch(id)
	if !ok {
		return ports.StoredGreeting{}, fmt.Errorf("greeting %q not found", id)
	}
	return ports.StoredGreeting{ID: id, Name: row.Name, Message: row.Message}, nil
}
