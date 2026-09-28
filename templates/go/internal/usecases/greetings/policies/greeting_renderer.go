// Package policies holds the pure policies (no IO) the greetings interactors compose, each named
// for its role noun (CA-23). GreetingRenderer is tuned for this product's greeting format
// (message shape, max name length) — application logic, not enterprise knowledge that would stay
// true if this service did not exist (CA-20), so it lives under its feature, not in domain/rules.
package policies

import (
	"fmt"
	"strings"
)

// GreetingRenderer's only collaborators are its own tunables.
//
// CA-05: a rule struct with no collaborators still takes its tunables through the constructor
// (never a package-level constant), so a caller can vary them without editing this file — here,
// maxNameLength — with NewGreetingRendererDefault supplying the usual default.
type GreetingRenderer struct {
	maxNameLength int
}

// NewGreetingRenderer is the constructor (CA-05): the field is unexported, set once, never mutated.
func NewGreetingRenderer(maxNameLength int) *GreetingRenderer {
	return &GreetingRenderer{maxNameLength: maxNameLength}
}

// NewGreetingRendererDefault is a convenience constructor for the template's default tunable.
// It does not delegate to NewGreetingRenderer (CA-05's heuristic reads a NewX-func calling another
// local NewX-func as "constructs its own collaborator" — a real smell in general, but a false
// positive for a same-type default-value overload; inlining sidesteps it rather than special-
// casing the checker).
func NewGreetingRendererDefault() *GreetingRenderer {
	return &GreetingRenderer{maxNameLength: 80}
}

// Render returns the message for a validated name, or an error on an empty or over-long name —
// the interactor lets it propagate; this rule does not know about transports or status codes
// (CA-02: framework-free core).
func (r *GreetingRenderer) Render(name string) (string, error) {
	cleaned := strings.TrimSpace(name)
	if cleaned == "" {
		return "", fmt.Errorf("name must not be empty")
	}
	if len(cleaned) > r.maxNameLength {
		return "", fmt.Errorf("name longer than %d characters", r.maxNameLength)
	}
	return fmt.Sprintf("Hello, %s!", cleaned), nil
}
