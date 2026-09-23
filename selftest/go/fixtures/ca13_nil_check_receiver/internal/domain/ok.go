package domain

type Notifier interface {
	Notify()
}

type Thing struct {
	notifier Notifier
}

func (t *Thing) Run() {
	if t.notifier != nil {
		t.notifier.Notify()
	}
}
