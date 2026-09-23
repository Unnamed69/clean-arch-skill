// Package store provides InMemoryStoreProvider (ring 3): owns the greeting store's lifecycle and
// is the sole reader of StoreCapacity (CA-07, CA-08). In-memory on purpose — the template must
// run with no live service; swap this for a real database provider without touching
// GreetingRepository or any inner ring.
package store

import (
	"context"
	"fmt"
	"sync"

	"example.com/app/internal/infrastructure"
)

// Row is the provider's own storage shape — never crosses a port (the repository maps it).
type Row struct {
	Name    string
	Message string
}

// InMemoryStoreProvider implements the lifecycle pair (Open/Close) every provider needs so
// Container can treat every provider identically (CA-05's Fix: a no-op Open is legal).
type InMemoryStoreProvider struct {
	capacity int
	mu       sync.Mutex
	rows     map[string]Row
}

// NewInMemoryStoreProvider is the constructor (CA-05): takes settings, constructs no collaborator.
func NewInMemoryStoreProvider(settings infrastructure.Settings) *InMemoryStoreProvider {
	return &InMemoryStoreProvider{capacity: settings.StoreCapacity, rows: make(map[string]Row)}
}

// Open: no socket to open; the lifecycle pair still exists so Container can treat every provider
// identically (a no-op Open is legal per CA-05's Fix).
func (p *InMemoryStoreProvider) Open(_ context.Context) error {
	return nil
}

// Close clears the in-memory rows.
func (p *InMemoryStoreProvider) Close(_ context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.rows = make(map[string]Row)
	return nil
}

// Insert stores a row, enforcing capacity.
func (p *InMemoryStoreProvider) Insert(id, name, message string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.rows) >= p.capacity {
		return fmt.Errorf("store at capacity (%d)", p.capacity)
	}
	p.rows[id] = Row{Name: name, Message: message}
	return nil
}

// Fetch returns a row and whether it was found.
func (p *InMemoryStoreProvider) Fetch(id string) (Row, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	row, ok := p.rows[id]
	return row, ok
}
