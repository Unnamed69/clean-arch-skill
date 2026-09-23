package usecases

type OkDTO struct {
	Value int
}

func (o *OkDTO) Run() {
	for {
		o.Value++
	}
}
