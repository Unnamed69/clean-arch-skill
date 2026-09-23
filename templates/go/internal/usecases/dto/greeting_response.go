// Package dto is what a handler gets back (ring 2) — never the domain entity itself (CA-04).
package dto

// GreetingResponse is a named immutable record: a plain struct returned by value.
type GreetingResponse struct {
	ID       string
	Message  string
	Notified bool
}
