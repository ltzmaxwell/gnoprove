package copybynamesharestheinnerstruct

type T struct{ x int }

type E struct{ t T }

// @ ensures result == 3
func F() int {
	e := E{T{5}}
	f := e
	p := &e.t
	p.x = 3
	return f.t.x
}
