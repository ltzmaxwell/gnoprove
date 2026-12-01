package seqcell

import "gno.land/p/nt/seqid/v0"

// A scalar with pointer methods (seqid.ID is a uint64 with Next) held as a
// package-level variable or a struct field sits in a cell, so x.Next() -- Go's
// (&x).Next() -- has a location to pass.

/*@
// Assumed, not proved: these stand in for p/nt/seqid's own bodies.
assume func (i *seqid.ID) Next() seqid.ID
  requires acc(i)
  ensures  acc(i) && *i == old(*i) + 1 && result == *i

assume func (i *seqid.ID) TryNext() (seqid.ID, bool)
  requires acc(i)
  ensures  acc(i)
@*/

var next seqid.ID

// A contract naming next reads its cell, the location Next writes.
// @ ensures res0 == old(next) + 1
// @ ensures next == res0
func Mint() seqid.ID {
	return next.Next()
}

type Store struct {
	gen seqid.ID
}

// @ requires acc(s.gen)
// @ ensures  acc(s.gen)
func (s *Store) Take() (seqid.ID, bool) {
	return s.gen.TryNext()
}
