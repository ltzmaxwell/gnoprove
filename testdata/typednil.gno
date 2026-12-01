package chal

import "gno.land/p/nt/avl/v0"

type T struct{ n int }

type S struct {
	m avl.Tree
}

// @ use "avl/map" S

// @ ensures result
func TypedNilIsNil() bool {
	var p *T = nil
	var x any = p
	return x == nil
}

// @ requires reads(s.m) && owns(MapTree(s.m))
// @ ensures  reads(s.m) && owns(MapTree(s.m))
// @ ensures  !result
func (s *S) HasAfterRemove(k string) bool {
	s.m.Remove(k)
	return s.m.Has(k)
}
