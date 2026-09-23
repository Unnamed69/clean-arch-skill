package utils

import "github.com/lib/pq"

func NewArray() pq.StringArray {
	return pq.StringArray{}
}
