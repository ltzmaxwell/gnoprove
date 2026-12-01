package addrset

// Verbatim from gno.land/p/moul/addrset/v0 (readonly.gno) but for `// @` lines.
// A read-only view is a permission, not a flag: every method takes a read of
// the set and hands the same read back, so a write through it is unprovable.

// ReadonlySet is a read-only view of a *Set. Cross-package callers cannot
// mutate the underlying set through this type: it exposes no mutator
// methods and holds the *Set in an unexported field, so a foreign realm
// can neither reach the set nor invoke Add/Remove on it.
//
// A ReadonlySet is a thin handle over the live Set (it does not copy or
// snapshot), so reads through it always reflect the Set's current contents.
type ReadonlySet struct {
	set *Set
}

// NewReadonlySet returns a read-only view of s.
// @ requires reads(s.tree)
// @ ensures  reads(s.tree) && owns(result.set) && result.set == s
func NewReadonlySet(s *Set) *ReadonlySet {
	return &ReadonlySet{set: s}
}

// Readonly returns a read-only view of the set.
// @ requires reads(s.tree)
// @ ensures  reads(s.tree) && owns(result.set) && result.set == s
func (s *Set) Readonly() *ReadonlySet {
	return NewReadonlySet(s)
}

// Has reports whether addr is in the underlying set.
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

// IterateByOffset walks the underlying set in sorted order, starting at
// offset and visiting up to count addresses. fn returns true to stop early;
// IterateByOffset returns true if iteration was stopped that way.
//
// The wrapped Set.IterateByOffset has no return value, so the "stopped"
// result is synthesized from the last callback return via a
// closure-captured local.
// @ requires fn is AddrVisitor
// @ requires reads(r.set.tree)
// @ ensures  reads(r.set.tree) && unchanged(r.set.tree)
func (r ReadonlySet) IterateByOffset(offset, count int, fn func(addr address) bool) (stopped bool) {
	r.set.IterateByOffset(offset, count, func(a address) bool {
		stopped = fn(a)
		return stopped
	})
	return stopped
}

// ReverseIterateByOffset is IterateByOffset in reverse (descending) order.
// @ requires fn is AddrVisitor
// @ requires reads(r.set.tree)
// @ ensures  reads(r.set.tree) && unchanged(r.set.tree)
func (r ReadonlySet) ReverseIterateByOffset(offset, count int, fn func(addr address) bool) (stopped bool) {
	r.set.ReverseIterateByOffset(offset, count, func(a address) bool {
		stopped = fn(a)
		return stopped
	})
	return stopped
}
