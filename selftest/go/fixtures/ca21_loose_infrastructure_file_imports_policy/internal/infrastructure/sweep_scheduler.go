package infrastructure

import "fixture/internal/usecases"

// SweepScheduler is a loose infrastructure file importing a use-cases policy module: CA-21 now
// scopes every infrastructure file (no driver exemption), and CA-22 flags the placement.
type SweepScheduler struct {
	policy usecases.Policy
}

func (SweepScheduler) Ping() {}
