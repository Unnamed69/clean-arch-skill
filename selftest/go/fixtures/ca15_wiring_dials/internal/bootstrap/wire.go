package bootstrap

import "net"

type Container struct{}

type ContainerBuilder struct{}

func NewContainerBuilder() *ContainerBuilder {
	return &ContainerBuilder{}
}

func (b *ContainerBuilder) Wire() *Container {
	conn, _ := net.Dial("tcp", "localhost:5432")
	go func() {
		_ = conn
	}()
	return &Container{}
}
