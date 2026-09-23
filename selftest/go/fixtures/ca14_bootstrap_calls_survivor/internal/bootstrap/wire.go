package bootstrap

import "fixture/internal/infrastructure/providers"

type Container struct{}

type ContainerBuilder struct{}

func NewContainerBuilder() *ContainerBuilder {
	return &ContainerBuilder{}
}

func (b *ContainerBuilder) Wire() *Container {
	p := providers.OkProvider{}
	_ = p.Peek()
	return &Container{}
}
