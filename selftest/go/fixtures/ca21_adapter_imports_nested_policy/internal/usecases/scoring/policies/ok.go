package policies

// ScoreMultiplier is a pure policy nested at usecases/<feature>/policies/ — the layout CA-23
// enforces. CA-21 must still see it as a policy module, not as contract.
type ScoreMultiplier struct {
	Multiplier int
}

func (p ScoreMultiplier) Compute(x int) int {
	return x * p.Multiplier
}
