package infrastructure

// SweepScheduler is a loose file at the infrastructure root — outside providers/, repositories/,
// generated dirs and the settings module, so outside every import contract (the CA-22 violation).
// A trigger belongs in interfaces/scheduling/ as a SweepTimer.
type SweepScheduler struct{}

func (SweepScheduler) Ping() {}
