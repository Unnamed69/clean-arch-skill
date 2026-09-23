package usecases

import "github.com/lib/pq"

type OkDTO struct {
	Arr pq.StringArray
}
