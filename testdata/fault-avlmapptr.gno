package chal

import "gno.land/p/nt/avl/v0"

type S struct {
	a *avl.Tree
	b *avl.Tree
}

// @ use "avl/map" S

// @ requires reads(s.a) && owns(MapTree(s.a)) && reads(s.b) && owns(MapTree(s.b))
// @ ensures  reads(s.a) && owns(MapTree(s.a)) && reads(s.b) && owns(MapTree(s.b))
// @ ensures  stored(s.b, "k") == old(stored(s.b, "k"))
func (s *S) SetA() {
	s.a.Set("k", true)
}

type V struct {
	x avl.Tree
	y avl.Tree
}
