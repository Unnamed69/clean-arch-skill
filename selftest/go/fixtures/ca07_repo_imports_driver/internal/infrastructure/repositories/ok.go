package repositories

import "github.com/lib/pq"

type OkRepository struct {
	driver pq.Driver
}
