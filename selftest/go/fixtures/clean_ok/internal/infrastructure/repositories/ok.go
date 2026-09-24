package repositories

import "fixture/internal/usecases/ports"

// OkRepository imports only the contract (ports) from usecases — the one import an adapter may
// take directly (CA-21).
type OkRepository struct {
	port ports.OkPort
}

func (OkRepository) Ping() {}
