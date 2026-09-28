package ports

type OkPort interface {
	Ping() error
}
