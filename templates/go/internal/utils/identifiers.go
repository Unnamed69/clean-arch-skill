// Package utils is ring 0 (CA-03): stdlib only, one category per file. Free functions are legal
// HERE ONLY (CA-06's one exemption besides constructors and the entry point) — nothing below is
// a struct because nothing here holds state or needs a collaborator.
package utils

import (
	"crypto/rand"
	"encoding/hex"
)

// NewID returns a fresh opaque identifier. No entropy source is injected: this is a pure stdlib
// call, not a collaborator — a component that needs a REPLACEABLE id source takes one as a
// constructor parameter instead of calling this directly (CA-05's value-vs-collaborator line).
func NewID() string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}
