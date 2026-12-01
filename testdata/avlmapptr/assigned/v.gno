package p

import "gno.land/p/nt/avl/v0"

// @ use "avl/map" S
type S struct{ a *avl.Tree }

func (s *S) Copy(o *S) {
	s.a = o.a
}
