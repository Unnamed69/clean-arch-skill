// Package greetings holds the CreateGreeting interactor (ring 2, feature folder under
// usecases/) and the GreetingPolicy it composes.
package greetings

import (
	"context"

	"example.com/app/internal/domain/entities"
	"example.com/app/internal/usecases/dto"
	"example.com/app/internal/usecases/ports"
	"example.com/app/internal/utils"
)

// CreateGreeting is the one use case this template ships.
//
// CA-05: every collaborator — the store port, the notifier port, the domain rule — arrives
// through the constructor; the composition root builds all three. CA-04: it reaches the outside
// world only through GreetingStore/Notifier, both declared in usecases/ports, and maps the
// domain Greeting to the GreetingResponse DTO before returning.
type CreateGreeting struct {
	store    ports.GreetingStore
	notifier ports.Notifier
	policy   *GreetingPolicy
}

// NewCreateGreeting is the constructor (CA-05): takes every collaborator, constructs none.
func NewCreateGreeting(store ports.GreetingStore, notifier ports.Notifier, policy *GreetingPolicy) *CreateGreeting {
	return &CreateGreeting{store: store, notifier: notifier, policy: policy}
}

// Execute runs the use case.
func (c *CreateGreeting) Execute(ctx context.Context, name string) (dto.GreetingResponse, error) {
	message, err := c.policy.Render(name)
	if err != nil {
		return dto.GreetingResponse{}, err
	}
	greeting := entities.Greeting{ID: utils.NewID(), Name: name, Message: message}
	stored, err := c.store.Save(ctx, greeting)
	if err != nil {
		return dto.GreetingResponse{}, err
	}
	result, err := c.notifier.Notify(ctx, stored)
	if err != nil {
		return dto.GreetingResponse{}, err
	}
	return dto.GreetingResponse{ID: stored.ID, Message: stored.Message, Notified: result.Delivered}, nil
}
