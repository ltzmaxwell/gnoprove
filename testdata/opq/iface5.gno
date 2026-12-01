package iface5

import "x/lib"

type Ctr struct{ n int }

type errBox struct{ p *Ctr }

func (e *errBox) Error() string { return "iface5: an owned pointer" }

func (e *errBox) Poke() { e.p.n = 7 }

// an own error type holding an owned pointer, handed to opaque code
// @ ensures res0 == 0
func Iface5() int {
	c := &Ctr{}
	var e error = &errBox{p: c}
	lib.PokeError(e)
	return c.n
}
