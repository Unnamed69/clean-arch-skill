// Package entities holds domain entities (ring 1): pure data, no behaviour worth a method yet.
package entities

// Greeting is a plain immutable record — nothing to inject into a thing with no collaborators
// (CA-05 declarative exemption).
type Greeting struct {
	ID      string
	Name    string
	Message string
}
