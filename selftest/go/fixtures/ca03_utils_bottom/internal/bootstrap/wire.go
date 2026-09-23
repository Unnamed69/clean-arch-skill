package bootstrap

type Container struct{}

type ContainerBuilder struct{}

func NewContainerBuilder() *ContainerBuilder {
	return &ContainerBuilder{}
}

func (b *ContainerBuilder) Wire() *Container {
	return &Container{}
}
