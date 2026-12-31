package nopanicmethodvalueofadivision

type T struct{ x int }

func (t T) V() int { return t.x }

// @ nopanic
func F(n int) bool {
	f := (T{1 / n}).V
	return f != nil
}
