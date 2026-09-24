// Package daemon is a nested usecases feature folder (proves the ring scan recognises a file
// two levels under usecases/, not just at its root).
package daemon

// Runner breaks on a stop flag — the CA-17 shape the "own break" exemption used to miss: a
// for {} whose body still WAITS (a select on the stop channel) before returning, so a daemon
// that stops cleanly is still a daemon (rules.md CA-17 Tripwire).
type Runner struct {
	stop chan struct{}
}

func (r *Runner) Run() {
	for {
		select {
		case <-r.stop:
			return
		default:
		}
	}
}
