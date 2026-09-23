package interfaces

import "github.com/lib/pq"

type OkHandler struct {
	Arr pq.StringArray
}
