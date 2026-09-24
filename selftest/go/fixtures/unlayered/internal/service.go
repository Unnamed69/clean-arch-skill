// A tiny vibe-coded package: no ring directories at all, several smells at once.
package service

import (
	"os"
	"time"
)

type Database struct{}

type Thing struct {
	db *Database
}

func NewThing() *Thing {
	return &Thing{db: NewDatabase()} // constructor instantiates its own collaborator (CA-05 shape)
}

func NewDatabase() *Database {
	return &Database{}
}

func (t *Thing) Run() {
	for {
		// unbounded scheduling loop outside any driver, waiting on the clock (CA-17 shape)
		time.Sleep(time.Second)
	}
}

func (t *Thing) Mode() string {
	if v, ok := interface{}(t).(interface{ Mode() string }); ok {
		return v.Mode()
	} else {
		return "unknown" // type-assert-with-fallback reflective read (CA-12 shape)
	}
}

func FetchConfig() string { // module-level function reading env directly (CA-06 + CA-08 shape)
	return os.Getenv("SERVICE_URL")
}
