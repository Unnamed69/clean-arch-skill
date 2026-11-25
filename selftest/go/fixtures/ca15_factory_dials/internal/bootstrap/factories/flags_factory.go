package factories

import "net"

type FlagsFactory struct{}

func NewFlagsFactory() *FlagsFactory {
	return &FlagsFactory{}
}

func (f *FlagsFactory) Reader() net.Conn {
	conn, _ := net.Dial("tcp", "localhost:5432")
	return conn
}
