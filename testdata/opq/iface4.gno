package iface4

import "x/lib"

type Ctr struct{ n int }

func (c *Ctr) Set() { c.n = 7 }

type Box struct{ V lib.I }

func (b Box) Get() lib.I { return b.V }

// an interface inside a struct field, the box handed to opaque code
// @ ensures res0 == 0
func Iface4() int {
	c := &Ctr{}
	lib.CallBox(Box{V: c})
	return c.n
}
