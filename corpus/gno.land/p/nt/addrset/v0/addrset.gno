package addrset

import "gno.land/p/nt/bptree/v0"

// Verbatim from gno.land/p/nt/addrset/v0. The property a read-only view
// exists for is not a postcondition but a permission: every method on
// ReadonlySet asks for a fraction of the Set and gives the same fraction
// back, and a fraction cannot be written through. Nothing says "does not
// mutate" -- the contract makes mutating unprovable.

type Set struct {
	tree bptree.BPTree
}

type ReadonlySet struct {
	set *Set
}

// NewReadonlySet returns a read-only view of s.
// @ requires reads(s.tree)
// @ ensures  reads(s.tree) && owns(result.set) && result.set == s
func NewReadonlySet(s *Set) *ReadonlySet {
	return &ReadonlySet{set: s}
}

// Has checks if an address exists in the set.
// @ requires reads(s.tree)
// @ ensures  reads(s.tree) && unchanged(s.tree)
func (s *Set) Has(addr address) bool {
	return s.tree.Has(string(addr))
}

// Size returns the number of addresses in the set.
// @ requires reads(s.tree)
// @ ensures  reads(s.tree) && unchanged(s.tree)
func (s *Set) Size() int {
	return s.tree.Size()
}

// Has reports whether addr is in the underlying set.
// Half the permission is all it takes, and all it is given: the set it
// reads through is the same set afterwards because nothing here could
// have written to it.
// @ requires reads(r.set.tree)
// @ ensures  reads(r.set.tree) && unchanged(r.set.tree)
func (r ReadonlySet) Has(addr address) bool {
	return r.set.Has(addr)
}

// Size returns the number of addresses in the underlying set.
// @ requires reads(r.set.tree)
// @ ensures  reads(r.set.tree) && unchanged(r.set.tree)
func (r ReadonlySet) Size() int {
	return r.set.Size()
}
