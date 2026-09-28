package greetings_test

import (
	"context"
	"testing"

	"example.com/app/internal/testsupport"
	"example.com/app/internal/usecases/greetings"
	"example.com/app/internal/usecases/greetings/policies"
	"example.com/app/internal/usecases/ports"
)

func TestCreateGreeting_Execute_savesAndNotifies(t *testing.T) {
	store := testsupport.NewFakeGreetingStore()
	notifier := testsupport.NewFakeNotifier(ports.NotificationResult{Delivered: true, Detail: "ok"})
	renderer := policies.NewGreetingRendererDefault()
	uc := greetings.NewCreateGreeting(store, notifier, renderer)

	resp, err := uc.Execute(context.Background(), "Ada")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Message != "Hello, Ada!" {
		t.Errorf("message = %q, want %q", resp.Message, "Hello, Ada!")
	}
	if !resp.Notified {
		t.Errorf("notified = false, want true")
	}
	if len(notifier.Notified) != 1 {
		t.Errorf("notifier called %d times, want 1", len(notifier.Notified))
	}
}

func TestCreateGreeting_Execute_rejectsEmptyName(t *testing.T) {
	store := testsupport.NewFakeGreetingStore()
	notifier := testsupport.NewFakeNotifier(ports.NotificationResult{})
	renderer := policies.NewGreetingRendererDefault()
	uc := greetings.NewCreateGreeting(store, notifier, renderer)

	if _, err := uc.Execute(context.Background(), "   "); err == nil {
		t.Fatal("expected an error for an empty name, got nil")
	}
	if len(notifier.Notified) != 0 {
		t.Errorf("notifier must not be called when the renderer rejects the name")
	}
}

func TestCreateGreeting_Execute_noNotifier(t *testing.T) {
	store := testsupport.NewFakeGreetingStore()
	renderer := policies.NewGreetingRendererDefault()
	uc := greetings.NewCreateGreeting(store, ports.NoNotifier{}, renderer)

	resp, err := uc.Execute(context.Background(), "Grace")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Notified {
		t.Errorf("NoNotifier must report Notified = false")
	}
}
