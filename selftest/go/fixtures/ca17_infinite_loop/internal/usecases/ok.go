package usecases

import "time"

type OkDTO struct {
	Value int
}

// Run is a daemon loop: an infinite for {} that WAITS (time.Sleep) — the flagged CA-17 shape.
func (o *OkDTO) Run() {
	for {
		o.Value++
		time.Sleep(time.Second)
	}
}
