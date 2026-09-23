package domain

type Thing struct {
	Port interface{}
}

func (t *Thing) Mode() string {
	if v, ok := t.Port.(interface{ Mode() string }); ok {
		return v.Mode()
	} else {
		return "unknown"
	}
}
