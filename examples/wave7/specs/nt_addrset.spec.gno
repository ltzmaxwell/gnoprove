// Sidecar specification for gno.land/p/nt/addrset/v0 (unmodified upstream).
//
// Proves Tier 1 set semantics and read-only view delegation across all 12
// functions of the official B+ tree-backed address set:
//   - Set.Add inserts string(addr), returns true iff newly added, increments
//     bsetSize by 1 iff newly added, and preserves all other addresses
//   - Set.Remove removes string(addr), returns true iff present, decrements
//     bsetSize by 1 iff removed, and preserves all other addresses
//   - Set.Has and ReadonlySet.Has return exact membership inBSet(s.tree, string(addr))
//   - Set.Size and ReadonlySet.Size return exact bsetSize(s.tree) >= 0
//   - NewReadonlySet / Set.Readonly return non-nil view bound to s
//   - IterateByOffset / ReverseIterateByOffset (Set & ReadonlySet) frame tree permissions
package addrset

// @ use "bptree/set"

// @ requires s != nil && reads(s.tree, 1/4) && s.tree != nil && acc(BSetTree(s.tree))
// @ ensures  reads(s.tree, 1/4) && acc(BSetTree(s.tree))
// @ ensures  inBSet(s.tree, string(addr))
// @ ensures  result == !old(inBSet(s.tree, string(addr)))
// @ ensures  forall k string :: {inBSet(s.tree, k)} k != string(addr) ==> inBSet(s.tree, k) == old(inBSet(s.tree, k))
// @ ensures  bsetSize(s.tree) == old(bsetSize(s.tree)) + ite(result, 1, 0)
func (s *Set) Add(addr address) bool

// @ requires s != nil && reads(s.tree, 1/4) && s.tree != nil && acc(BSetTree(s.tree))
// @ ensures  reads(s.tree, 1/4) && acc(BSetTree(s.tree))
// @ ensures  !inBSet(s.tree, string(addr))
// @ ensures  result == old(inBSet(s.tree, string(addr)))
// @ ensures  forall k string :: {inBSet(s.tree, k)} k != string(addr) ==> inBSet(s.tree, k) == old(inBSet(s.tree, k))
// @ ensures  bsetSize(s.tree) == old(bsetSize(s.tree)) - ite(result, 1, 0)
func (s *Set) Remove(addr address) bool

// @ requires s != nil && reads(s.tree, 1/4) && s.tree != nil && acc(BSetTree(s.tree), 1/4)
// @ ensures  reads(s.tree, 1/4) && acc(BSetTree(s.tree), 1/4)
// @ ensures  result == inBSet(s.tree, string(addr))
func (s *Set) Has(addr address) bool

// @ requires s != nil && reads(s.tree, 1/4) && s.tree != nil && acc(BSetTree(s.tree), 1/4)
// @ ensures  reads(s.tree, 1/4) && acc(BSetTree(s.tree), 1/4)
// @ ensures  result == bsetSize(s.tree) && result >= 0
func (s *Set) Size() int

// @ requires s != nil && cb != nil && reads(s.tree, 1/4) && s.tree != nil && acc(BSetTree(s.tree), 1/2)
// @ ensures  reads(s.tree, 1/4) && acc(BSetTree(s.tree), 1/2)
func (s *Set) IterateByOffset(offset int, count int, cb func(addr address) bool)

// @ requires s != nil && cb != nil && reads(s.tree, 1/4) && s.tree != nil && acc(BSetTree(s.tree), 1/2)
// @ ensures  reads(s.tree, 1/4) && acc(BSetTree(s.tree), 1/2)
func (s *Set) ReverseIterateByOffset(offset int, count int, cb func(addr address) bool)

// @ ensures result != nil && acc(result.set) && result.set == s
func NewReadonlySet(s *Set) *ReadonlySet

// @ ensures result != nil && acc(result.set) && result.set == s
func (s *Set) Readonly() *ReadonlySet

// @ requires r.set != nil && reads(r.set.tree, 1/4) && r.set.tree != nil && acc(BSetTree(r.set.tree), 1/4)
// @ ensures  reads(r.set.tree, 1/4) && acc(BSetTree(r.set.tree), 1/4)
// @ ensures  result == inBSet(r.set.tree, string(addr))
func (r ReadonlySet) Has(addr address) bool

// @ requires r.set != nil && reads(r.set.tree, 1/4) && r.set.tree != nil && acc(BSetTree(r.set.tree), 1/4)
// @ ensures  reads(r.set.tree, 1/4) && acc(BSetTree(r.set.tree), 1/4)
// @ ensures  result == bsetSize(r.set.tree) && result >= 0
func (r ReadonlySet) Size() int

// fn is an unconstrained caller callback; tree predicate is soundly havocked on re-entry.
// @ requires r.set != nil && fn != nil && reads(r.set.tree, 1/2) && r.set.tree != nil && acc(BSetTree(r.set.tree), 1/2)
// @ ensures  reads(r.set.tree, 1/2)
func (r ReadonlySet) IterateByOffset(offset, count int, fn func(addr address) bool) (stopped bool)

// @ requires r.set != nil && fn != nil && reads(r.set.tree, 1/2) && r.set.tree != nil && acc(BSetTree(r.set.tree), 1/2)
// @ ensures  reads(r.set.tree, 1/2)
func (r ReadonlySet) ReverseIterateByOffset(offset, count int, fn func(addr address) bool) (stopped bool)
