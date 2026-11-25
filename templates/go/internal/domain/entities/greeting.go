// Package entities holds domain entities (ring 1). Greeting has no invariant yet; when one appears
// (a rule true of this data wherever it is used), it is a method on the struct, never a use-case
// policy (CA-20).
package entities

// Greeting is a plain immutable record — nothing to inject into a thing with no collaborators
// (CA-05 declarative exemption).
type Greeting struct {
	ID      string
	Name    string
	Message string
}
