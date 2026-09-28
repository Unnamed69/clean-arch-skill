package repositories

import "fixture/internal/usecases/scoring/policies"

// OkRepository imports a NESTED use-cases policy package (usecases/<feature>/policies) directly —
// the CA-21 violation at the depth the interactor/policy split puts every policy.
type OkRepository struct {
	policy policies.ScoreMultiplier
}

func (OkRepository) Ping() {}
