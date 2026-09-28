package usecases

// pollScheduler is unexported, so the placement's name pattern ignores it — the banned suffix
// still applies to every top-level type.
type pollScheduler struct{}

func (pollScheduler) Tick() {}
