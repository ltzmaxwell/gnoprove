package iface2

import "x/lib"

type Ctr struct{ n int }

func (c *Ctr) Set() { c.n = 7 }

type Setter interface{ Set() }

type W struct{ *Ctr }

// a struct value implementing a local interface by promotion
// @ ensures res0 == 0
func Iface2() int {
	c := &Ctr{}
	var i Setter = W{c}
	lib.Call(i)
	return c.n
}
