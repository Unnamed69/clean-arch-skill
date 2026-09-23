package domain

type Collaborator struct{}

func NewCollaborator() *Collaborator {
	return &Collaborator{}
}

type Thing struct {
	collaborator *Collaborator
}

func NewThing() *Thing {
	return &Thing{collaborator: NewCollaborator()}
}
