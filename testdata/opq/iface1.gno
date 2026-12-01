package iface1

import "x/lib"

type Ctr struct{ n int }

func (c *Ctr) Set() { c.n = 7 }

// an own pointer type in a foreign interface, handed to opaque code
// @ ensures res0 == 0
func Iface1() int {
	c := &Ctr{}
	var i lib.I = c
	lib.Call(i)
	return c.n
}
