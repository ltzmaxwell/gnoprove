package p_crossrealm
// Verbatim from gno.land/p/demo/tests/p_crossrealm/v0: the whole package,
// but for `// @` lines. Touch returns the receiver it bumped by one; Print
// reads both fields and renders them.

import (
	"chain/runtime"
	"chain/runtime/unsafe"
)

type Stringer interface {
	String() string
}

type Container struct {
	A int
	B Stringer
}

// @ requires owns(c.A)

// @ ensures  owns(c.A) && c.A == old(c.A) + 1 && result == c

func (c *Container) Touch() *Container {
	c.A += 1
	return c
}

// @ requires reads(c.A) && reads(c.B)

// @ ensures  reads(c.A) && reads(c.B)

func (c *Container) Print() {
	println("A:", c.A)
	if c.B == nil {
		println("B: undefined")
	} else {
		println("B:", c.B.String())
	}
}

// @ use "std/realm"

// @ ensures result.IsCurrent()

func CurrentRealm() runtime.Realm {
	return unsafe.CurrentRealm()
}
