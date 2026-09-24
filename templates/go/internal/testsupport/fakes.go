// Package testsupport holds fakes for the ports, used by unit tests only (CA-19: this package is
// built and executed by the unit suite itself, via the tests in internal/usecases/greetings and
// internal/bootstrap, so a constructor-arity drift here fails fast instead of only under an
// integration marker).
package testsupport

import (
	"context"
	"fmt"

	"example.com/app/internal/domain/entities"
	"example.com/app/internal/usecases/ports"
)

// FakeGreetingStore is an in-memory ports.GreetingStore for tests.
type FakeGreetingStore struct {
	Rows    map[string]ports.StoredGreeting
	SaveErr error
}

// NewFakeGreetingStore is the constructor (CA-05).
func NewFakeGreetingStore() *FakeGreetingStore {
	return &FakeGreetingStore{Rows: make(map[string]ports.StoredGreeting)}
}

func (f *FakeGreetingStore) Save(_ context.Context, g entities.Greeting) (ports.StoredGreeting, error) {
	if f.SaveErr != nil {
		return ports.StoredGreeting{}, f.SaveErr
	}
	stored := ports.StoredGreeting{ID: g.ID, Name: g.Name, Message: g.Message}
	f.Rows[g.ID] = stored
	return stored, nil
}

func (f *FakeGreetingStore) Get(_ context.Context, id string) (ports.StoredGreeting, error) {
	row, ok := f.Rows[id]
	if !ok {
		return ports.StoredGreeting{}, fmt.Errorf("greeting %q not found", id)
	}
	return row, nil
}

// FakeNotifier is a ports.Notifier fake that records every greeting it was asked to notify.
type FakeNotifier struct {
	Notified []ports.StoredGreeting
	Result   ports.NotificationResult
	Err      error
}

// NewFakeNotifier is the constructor (CA-05).
func NewFakeNotifier(result ports.NotificationResult) *FakeNotifier {
	return &FakeNotifier{Result: result}
}

func (f *FakeNotifier) Notify(_ context.Context, g ports.StoredGreeting) (ports.NotificationResult, error) {
	if f.Err != nil {
		return ports.NotificationResult{}, f.Err
	}
	f.Notified = append(f.Notified, g)
	return f.Result, nil
}

// FakeLifecycle is a bootstrap.Lifecycle fake that records Open/Close calls and can fail either.
type FakeLifecycle struct {
	Name      string
	OpenErr   error
	CloseErr  error
	Opened    bool
	Closed    bool
	OpenCalls *[]string // shared slice across a test's providers, to assert boot/close order
}

// NewFakeLifecycle is the constructor (CA-05).
func NewFakeLifecycle(name string, calls *[]string) *FakeLifecycle {
	return &FakeLifecycle{Name: name, OpenCalls: calls}
}

func (f *FakeLifecycle) Open(_ context.Context) error {
	if f.OpenErr != nil {
		return f.OpenErr
	}
	f.Opened = true
	if f.OpenCalls != nil {
		*f.OpenCalls = append(*f.OpenCalls, "open:"+f.Name)
	}
	return nil
}

func (f *FakeLifecycle) Close(_ context.Context) error {
	f.Closed = true
	if f.OpenCalls != nil {
		*f.OpenCalls = append(*f.OpenCalls, "close:"+f.Name)
	}
	return f.CloseErr
}
