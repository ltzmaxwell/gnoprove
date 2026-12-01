package p

import "gno.land/p/nt/avl/v0"

// @ use "avl/map" S
type S struct{ a *avl.Tree }

func build(o *S) S {
	return S{a: o.a}
}
