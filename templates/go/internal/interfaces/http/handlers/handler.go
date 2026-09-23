// Package handlers holds the common shape every route-owning struct exposes.
package handlers

import "net/http"

// Handler is the shape every handler exposes so bootstrap can mount it with no per-handler
// special-casing. An interface needs no constructor of its own — declarative under CA-05.
type Handler interface {
	Register(mux *http.ServeMux)
}
