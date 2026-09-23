package repositories

import "github.com/lib/pq"

type OkRepository struct {
	Arr pq.StringArray
}
