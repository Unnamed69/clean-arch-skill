package policies_test

import (
	"testing"

	"example.com/app/internal/usecases/greetings/policies"
)

func TestGreetingRenderer_Render_trimsAndGreets(t *testing.T) {
	got, err := policies.NewGreetingRendererDefault().Render("  Ada ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Hello, Ada!" {
		t.Errorf("message = %q, want %q", got, "Hello, Ada!")
	}
}

func TestGreetingRenderer_Render_rejectsOverLongName(t *testing.T) {
	if _, err := policies.NewGreetingRenderer(3).Render("Grace"); err == nil {
		t.Fatal("expected an error for a name over the max length, got nil")
	}
}
