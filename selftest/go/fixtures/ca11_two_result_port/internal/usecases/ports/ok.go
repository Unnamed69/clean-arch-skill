package ports

type OkPort interface {
	Fetch() (int, string)
}
