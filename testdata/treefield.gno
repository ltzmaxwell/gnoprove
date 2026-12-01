package treefield

import (
	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/bptree/v0"
)

// A tree a pointer receiver reaches through a field: the predicate is keyed
// on the reference the field holds, so the field read must arrive with it,
// and it must come first: the body cannot name the tree otherwise.
type Ledger struct{ t avl.Tree }

// @ requires reads(Tree(l.t))
// @ ensures  reads(Tree(l.t))
func (l *Ledger) Size() int { return l.t.Size() }

// The same for a bptree held in a field.
// @ use "bptree/map"
type Store struct{ t *bptree.BPTree }

// @ requires reads(BTree(s.t))
// @ ensures  reads(BTree(s.t))
func (s *Store) Size() int { return s.t.Size() }

// A tree two fields in: every hop the body reads is granted.
type Inner struct{ t avl.Tree }
type Outer struct{ in *Inner }

// @ requires reads(Tree(o.in.t))
// @ ensures  reads(Tree(o.in.t))
func (o *Outer) Size() int { return o.in.t.Size() }

// A value receiver's fields are parts of the value, not locations: there is
// no field read to grant and the predicate stands alone.
type Value struct{ t avl.Tree }

// @ requires reads(Tree(v.t))
// @ ensures  reads(Tree(v.t))
func (v Value) Size() int { return v.t.Size() }

// A field read the author already grants keeps the author's share: the read
// only has to be positive, so it is neither raised nor granted twice.
// @ requires reads(l.t, 1/8) && reads(Tree(l.t))
// @ ensures  reads(l.t, 1/8) && reads(Tree(l.t))
func (l *Ledger) Holds(k string) bool { return l.t.Has(k) }
