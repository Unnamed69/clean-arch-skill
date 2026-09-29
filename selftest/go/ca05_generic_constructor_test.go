// CA-05 over generic constructors: explicit type arguments must not hide `NewBuf[T]()`.
package selftest

import "testing"

func TestCA05GenericConstructorCallIsFlagged(t *testing.T) {
	cases := map[string]string{
		"one type arg":  "NewBuf[int]()",
		"two type args": "NewPair[int, string]()",
	}
	for name, call := range cases {
		t.Run(name, func(t *testing.T) {
			root := cleanCopy(t, "")
			plant(t, root, map[string]string{"internal/domain/generic.go": `package domain

type Buf[T any] struct{}

func NewBuf[T any]() *Buf[T] { return &Buf[T]{} }

type Pair[K comparable, V any] struct{}

func NewPair[K comparable, V any]() *Pair[K, V] { return &Pair[K, V]{} }

type Holder struct{ held any }

func NewHolder() *Holder {
	return &Holder{held: ` + call + `}
}
`})
			found := runAll(t, root)
			if len(found) != 1 || found[0].RuleID != "CA-05" || found[0].Line != 14 {
				t.Errorf("expected one CA-05 at line 14, got %v", findingTuples(found))
			}
		})
	}
}
