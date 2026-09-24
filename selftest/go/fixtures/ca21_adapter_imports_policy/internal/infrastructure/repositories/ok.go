package repositories

import "fixture/internal/usecases"

// OkRepository imports a use-cases POLICY module directly (not ports/dto/errors/config) — the
// CA-21 violation: an adapter deciding WHAT by reaching past the port contract.
type OkRepository struct {
	policy usecases.Policy
}

func (OkRepository) Ping() {}
