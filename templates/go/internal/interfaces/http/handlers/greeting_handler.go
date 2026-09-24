// Package handlers — GreetingHandler: POST /greetings, the one route this template ships.
//
// CA-16: the constructor takes the INTERACTOR (*greetings.CreateGreeting), never a port — the
// handler has no type from usecases/ports in its signature, only the transport-facing request
// model declared right here.
package handlers

import (
	"encoding/json"
	"net/http"

	"example.com/app/internal/usecases/greetings"
)

// CreateGreetingRequest is the transport-facing request body.
type CreateGreetingRequest struct {
	Name string `json:"name"`
}

// GreetingHandler owns the /greetings route.
type GreetingHandler struct {
	createGreeting *greetings.CreateGreeting
}

// NewGreetingHandler is the constructor (CA-05): takes the interactor, constructs nothing.
func NewGreetingHandler(createGreeting *greetings.CreateGreeting) *GreetingHandler {
	return &GreetingHandler{createGreeting: createGreeting}
}

// Register mounts this handler's route on mux (Go 1.22+ pattern syntax).
func (h *GreetingHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /greetings", h.create)
}

func (h *GreetingHandler) create(w http.ResponseWriter, r *http.Request) {
	var req CreateGreetingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	response, err := h.createGreeting.Execute(r.Context(), req.Name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}
