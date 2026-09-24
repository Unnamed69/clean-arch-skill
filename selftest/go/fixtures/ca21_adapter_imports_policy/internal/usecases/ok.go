package usecases

// Policy is a use-cases policy the interactor composes — the kind of module CA-21 forbids an
// adapter from reaching into directly.
type Policy struct {
	Multiplier int
}

func (p Policy) Compute(x int) int {
	return x * p.Multiplier
}
