package routes

import "context"

type ServiceLocator struct{}

func Handle() {
	_ = context.WithValue(context.Background(), 0, ServiceLocator{})
}
