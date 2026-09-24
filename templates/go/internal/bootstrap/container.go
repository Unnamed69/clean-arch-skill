// Package bootstrap is the composition root (ring 4): ContainerBuilder.Wire() + Container
// (Start/Close) + Server.
package bootstrap

import (
	"context"

	"example.com/app/internal/interfaces/http/handlers"
	"example.com/app/internal/usecases/greetings"
)

// Lifecycle is the only thing Container needs from a provider — both halves, so "everything
// under infrastructure/providers is openable AND closable" is a type fact, not a convention.
type Lifecycle interface {
	Open(ctx context.Context) error
	Close(ctx context.Context) error
}

// Container is the runtime bag Wire() assembles, and the owner of the two-phase lifecycle
// (CA-15).
type Container struct {
	providers      []Lifecycle // boot order; Start walks it, Close reverses it
	CreateGreeting *greetings.CreateGreeting
	Handlers       []handlers.Handler

	opened []Lifecycle // providers actually opened so far — closed on a failed Start, or by Close
}

// NewContainer is the constructor (CA-05): built only by Wire(), takes every field as a param.
func NewContainer(providers []Lifecycle, createGreeting *greetings.CreateGreeting, hs []handlers.Handler) *Container {
	return &Container{providers: providers, CreateGreeting: createGreeting, Handlers: hs}
}

// Start is phase two of the boot (CA-15): open every provider in boot order. A provider that
// cannot open aborts immediately; the providers already opened are closed in reverse before the
// error returns, so a failed Start never leaks an open connection with nothing left alive to
// close it.
func (c *Container) Start(ctx context.Context) error {
	for _, p := range c.providers {
		if err := p.Open(ctx); err != nil {
			c.closeOpened(ctx)
			return err
		}
		c.opened = append(c.opened, p)
	}
	return nil
}

// Close reverses boot order, providers only, and is idempotent: Server closes the container from
// both its shutdown path and a deferred call, and a second call must be a no-op.
func (c *Container) Close(ctx context.Context) error {
	return c.closeOpened(ctx)
}

func (c *Container) closeOpened(ctx context.Context) error {
	var firstErr error
	for i := len(c.opened) - 1; i >= 0; i-- {
		if err := c.opened[i].Close(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	c.opened = nil
	return firstErr
}
