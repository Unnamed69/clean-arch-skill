package domain

import "github.com/lib/pq"

type Ok struct {
	Arr pq.StringArray
}
