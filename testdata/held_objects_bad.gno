// The held-object negatives, in a package of their own so its single
// avl/objects model is the local type they own. Every function here is a
// deliberate failure: the prover must reject what it claims.
package avl

import "gno.land/p/nt/avl/v0"

// A key the tree does not hold, claimed for every callback invocation.
// @ ensures has(heldObjs, "nope")
func iterOrderWrong() {
	heldObjs.Iterate("", "", func(k string, v any) bool {
		// @ assert has(heldObjs, "nope")
		return false
	})
}

// The end of an ascending walk is exclusive; claiming it is visited fails.
// @ ensures has(heldObjs, "b")
func iterEndWrong() {
	heldObjs.Iterate("a", "b", func(k string, v any) bool {
		// @ assert k == "b"
		return false
	})
}

// A descending walk's end is inclusive, so the ascending claim fails.
// @ ensures forall k string :: {has(heldObjs, k)} has(heldObjs, k) ==> k < "b"
func iterReverseWrong() {
	heldObjs.ReverseIterate("a", "b", func(k string, v any) bool {
		// @ assert k < "b"
		return false
	})
}

// The model does not say the walk stops after the callback returns true, so
// claiming the next invocation has not happened yet fails.
// @ ensures !has(heldObjs, "b")
func iterStopWrong() {
	hit := false
	heldObjs.Iterate("", "", func(k string, v any) bool {
		if k == "b" {
			hit = true
			return true
		}
		// @ assert !hit
		return false
	})
}


// A tree of objects (avl/objects) and an invariant over a field its objects
// can change, stated on each negative (a package invariant here would bind
// every exported function above). Each must fail on that clause or on the
// model's keyOf clause, never on a permission.
// @ use "avl/objects" heldMethodWrong

var (
	heldObjs  avl.Tree
	heldCount int
)

type heldMethodWrong struct {
	claimed, refunded bool
	id                string
	fn                func()
}

// A receiver may be the caller's own (built fresh, or kept after Remove):
// closing it removes its id, which need not be a key, and still counts down.
// @ requires size(heldObjs) == heldCount && heldCount > 0
// @ requires forall k string :: {obj(heldObjs, k)} has(heldObjs, k) ==> obj(heldObjs, k).id == k
// @ ensures  size(heldObjs) == heldCount
func (s *heldMethodWrong) Close() {
	heldObjs.Remove(s.id)
	heldCount--
}

// A held-or-own receiver may also be nil: neither answer is provable.
// @ ensures !res0
func (s *heldMethodWrong) IsNilNot() bool {
	_ = heldObjs.Has("x")
	return s == nil
}

// An exported method storing its own receiver under two keys.
func (s *heldMethodWrong) RegisterTwice() {
	heldObjs.Set("a", s)
	heldObjs.Set("b", s)
}

// A deferred call through a field is a dynamic call at the exit: what it
// may re-enter and change is forgotten there.
// @ ensures s.claimed == old(s.claimed)
func (s *heldMethodWrong) DeferWrong() {
	defer func() { s.fn() }()
	s.refunded = s.refunded
}

// An exported method on a held object flipping the invariant's field.
// @ requires forall k string :: {obj(heldObjs, k)} has(heldObjs, k) ==> !(obj(heldObjs, k).claimed && obj(heldObjs, k).refunded)
// @ ensures  forall k string :: {obj(heldObjs, k)} has(heldObjs, k) ==> !(obj(heldObjs, k).claimed && obj(heldObjs, k).refunded)
func (s *heldMethodWrong) Flip() {
	s.claimed = true
	s.refunded = true
}

// A store of an object that breaks the invariant.
// @ requires forall k string :: {obj(heldObjs, k)} has(heldObjs, k) ==> !(obj(heldObjs, k).claimed && obj(heldObjs, k).refunded)
// @ ensures  forall k string :: {obj(heldObjs, k)} has(heldObjs, k) ==> !(obj(heldObjs, k).claimed && obj(heldObjs, k).refunded)
func treeObjWrong() {
	s := &heldMethodWrong{claimed: true, refunded: true}
	heldObjs.Set("bad", s)
}

// Get promises nothing contradictory: the assert-false probe, stated at the
// exit so the failure names the function.
// @ ensures false
func getThenFalse(key string) {
	_ = heldObjs.Get(key)
}

// Two Gets of one key are one object: both writes land on it.
// @ requires forall k string :: {obj(heldObjs, k)} has(heldObjs, k) ==> !(obj(heldObjs, k).claimed && obj(heldObjs, k).refunded)
// @ ensures  forall k string :: {obj(heldObjs, k)} has(heldObjs, k) ==> !(obj(heldObjs, k).claimed && obj(heldObjs, k).refunded)
func getTwice(key string) {
	a := heldObjs.Get(key)
	b := heldObjs.Get(key)
	if a != nil && b != nil {
		x := a.(*heldMethodWrong)
		y := b.(*heldMethodWrong)
		x.claimed = true
		y.refunded = true
	}
}

// One pointer under two keys: keyOf cannot be both.
func setSameTwice() {
	s := &heldMethodWrong{}
	heldObjs.Set("a", s)
	heldObjs.Set("b", s)
}

