package providers

type OkProvider struct{}

func (OkProvider) Ping() {}

func (OkProvider) Peek() string {
	return "peeked"
}
