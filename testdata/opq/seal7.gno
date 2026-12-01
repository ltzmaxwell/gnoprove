package seal7

import "x/lib"

type C struct{ n int }

// @ requires acc(c.n)
// @ ensures acc(c.n)
func (c *C) Set() { c.n = 7 }

// a sealed foreign box holds an own-package object and calls its method
// @ ensures res0 == 0
func Sealed() int {
	c := &C{}
	b := lib.NewAnyBox()
	b.Put(c)
	v := c.n
	b.Poke()
	return c.n - v
}
