package sub

// HelperPort sits one directory below usecases/ports/ — `usecases/ports/*.go` does not cross `/`,
// so no placement covers this file.
type HelperPort interface {
	Ping() error
}
