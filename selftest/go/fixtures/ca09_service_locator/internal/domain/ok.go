package domain

import "context"

type key int

type Ok struct{}

func (Ok) Stash(ctx context.Context, v int) context.Context {
	return context.WithValue(ctx, key(0), v)
}
