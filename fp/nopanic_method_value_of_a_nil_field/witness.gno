package nopanicmethodvalueofanilfield

type T struct{ x int }

func (t T) V() int { return t.x }

type R struct{ t T }

// @ nopanic
func F() bool {
	var p *R
	f := p.t.V
	return f != nil
}
