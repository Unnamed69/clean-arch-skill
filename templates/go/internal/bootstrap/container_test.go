package bootstrap

import (
	"context"
	"errors"
	"testing"

	"example.com/app/internal/infrastructure"
	"example.com/app/internal/testsupport"
)

func TestContainerBuilder_Wire_noLiveDependency(t *testing.T) {
	// NotificationsEnabled defaults to false, so Wire() never constructs the HTTP notifier
	// provider — this call touches no network and needs no live dependency at all (CA-15).
	settings := infrastructure.Settings{StoreCapacity: 10, GreetingMaxNameLength: 80}
	builder := NewContainerBuilder(settings)

	container := builder.Wire()

	if container.CreateGreeting == nil {
		t.Fatal("Wire() must build CreateGreeting")
	}
	if len(container.Handlers) != 1 {
		t.Fatalf("Handlers = %d, want 1", len(container.Handlers))
	}
	if len(container.providers) != 1 {
		t.Fatalf("providers = %d, want 1 (store only; notifier disabled)", len(container.providers))
	}
}

func TestContainer_Start_failureClosesWhatItOpened(t *testing.T) {
	var calls []string
	ok1 := testsupport.NewFakeLifecycle("ok1", &calls)
	failing := testsupport.NewFakeLifecycle("failing", &calls)
	failing.OpenErr = errors.New("boom")
	neverReached := testsupport.NewFakeLifecycle("never-reached", &calls)

	container := NewContainer([]Lifecycle{ok1, failing, neverReached}, nil, nil)

	err := container.Start(context.Background())
	if err == nil {
		t.Fatal("expected Start to fail")
	}
	if !ok1.Opened {
		t.Error("ok1 should have been opened before the failure")
	}
	if !ok1.Closed {
		t.Error("ok1 should have been closed after Start failed (CA-15: a failed Start closes what it opened)")
	}
	if neverReached.Opened {
		t.Error("neverReached must not have been opened — Start stops at the first failure")
	}
	if neverReached.Closed {
		t.Error("neverReached was never opened, so it must not be closed")
	}
}

func TestContainer_Close_isIdempotent(t *testing.T) {
	var calls []string
	p := testsupport.NewFakeLifecycle("p", &calls)
	container := NewContainer([]Lifecycle{p}, nil, nil)

	if err := container.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := container.Close(context.Background()); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	closesAfterFirst := 0
	for _, c := range calls {
		if c == "close:p" {
			closesAfterFirst++
		}
	}
	if err := container.Close(context.Background()); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	closesAfterSecond := 0
	for _, c := range calls {
		if c == "close:p" {
			closesAfterSecond++
		}
	}
	if closesAfterSecond != closesAfterFirst {
		t.Errorf("second Close must be a no-op: close count went from %d to %d", closesAfterFirst, closesAfterSecond)
	}
}
