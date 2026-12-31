package nopanicmethodvalueofatypetest

type T struct{ x int }

func (t T) V() int { return t.x }

// @ nopanic
func G(a any) bool {
	f := a.(T).V
	return f != nil
}
