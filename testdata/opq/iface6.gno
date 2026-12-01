package iface6

import "x/lib"

type Ctr struct{ n int }

type M map[string]*Ctr

func (m M) Set() { for _, c := range m { c.n = 7 } }

// a named map type with a method, implementing the interface
// @ ensures res0 == 0
func Iface6() int {
	c := &Ctr{}
	var i lib.I = M{"k": c}
	lib.Call(i)
	return c.n
}
