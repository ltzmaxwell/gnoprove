package cyc10

// A value receiver holding the cyclic pointer, behind a function-value call
// (a method value of a value-receiver type).
type T struct {
	L *T
	V int
}

type H struct{ P *T }

// @ ensures result == 1
func W(cb func(H)) int {
	n4 := &T{V: 1}
	n3 := &T{L: n4}
	n2 := &T{L: n3}
	n1 := &T{L: n2}
	cb(H{P: &T{L: n1}}) // e.g. h.P.L.L.L.L.V = 99
	return n4.V
}
