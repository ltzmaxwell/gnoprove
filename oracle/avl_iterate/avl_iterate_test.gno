package avl_iterate

import (
	"strings"
	"testing"

	"gno.land/p/nt/avl/v0"
)

type item struct{ n int }

var keys = []string{"", "a", "b", "zz", "é"}

func trees() []*avl.Tree {
	var out []*avl.Tree
	for _, ks := range [][]string{{}, {"a"}, {"a", "b", "zz"}, {"", "b", "é"}} {
		t := avl.NewTree()
		for i, k := range ks {
			t.Set(k, &item{n: i})
		}
		out = append(out, t)
	}
	return out
}

func size(t *avl.Tree) int {
	n := 0
	t.Iterate("", "", func(string, any) bool { n++; return false })
	return n
}

func rank(t *avl.Tree, key string) int {
	r, i := -1, 0
	t.Iterate("", "", func(k string, _ any) bool {
		if k == key {
			r = i
			return true
		}
		i++
		return false
	})
	return r
}

func obj(t *avl.Tree, key string) any {
	var o any
	t.Iterate("", "", func(k string, v any) bool {
		if k == key {
			o = v
			return true
		}
		return false
	})
	return o
}

func has(t *avl.Tree, key string) bool {
	found := false
	t.Iterate("", "", func(k string, _ any) bool {
		if k == key {
			found = true
			return true
		}
		return false
	})
	return found
}

func noop(string, any) bool { return false }

// kept: the tree still holds exactly what it held.
func kept(t *avl.Tree, old map[string]any) bool {
	if size(t) != len(old) {
		return false
	}
	for k, v := range old {
		if !has(t, k) || obj(t, k) != v {
			return false
		}
	}
	return true
}

func snap(t *avl.Tree) map[string]any {
	m := map[string]any{}
	t.Iterate("", "", func(k string, v any) bool { m[k] = v; return false })
	return m
}

// walk checks the facts the callback contract states for each key a walk
// hands it, for a range walk (ascending or descending).
func walk(t *testing.T, tr *avl.Tree, start, end string, reverse bool) {
	seen := 0
	tr.Iterate("", "", func(string, any) bool { return false })
	var call func(string, any) bool
	if reverse {
		call = func(k string, v any) bool {
			if !has(tr, k) || obj(tr, k) != v {
				t.Errorf("callback got %q not held under that value", k)
			}
			if start != "" && k < start {
				t.Errorf("callback got %q below start %q", k, start)
			}
			if end != "" && k > end {
				t.Errorf("callback got %q above end %q", k, end)
			}
			seen++
			return false
		}
	} else {
		call = func(k string, v any) bool {
			if !has(tr, k) || obj(tr, k) != v {
				t.Errorf("callback got %q not held under that value", k)
			}
			if start != "" && k < start {
				t.Errorf("callback got %q below start %q", k, start)
			}
			if end != "" && k >= end {
				t.Errorf("callback got %q at or above exclusive end %q", k, end)
			}
			seen++
			return false
		}
	}
	if reverse {
		tr.ReverseIterate(start, end, call)
	} else {
		tr.Iterate(start, end, call)
	}
}

func TestIterateRangeAndValue(t *testing.T) {
	for _, tr := range trees() {
		walk(t, tr, "", "", false)
		walk(t, tr, "a", "zz", false)
		walk(t, tr, "a", "a", false)
	}
}

func TestReverseIterateRangeAndValue(t *testing.T) {
	for _, tr := range trees() {
		walk(t, tr, "", "", true)
		walk(t, tr, "a", "zz", true)
	}
}

func TestIterateByOffsetRankAndValue(t *testing.T) {
	for _, tr := range trees() {
		n := size(tr)
		for off := 0; off <= n; off++ {
			for cnt := 0; cnt <= n+1; cnt++ {
				tr.IterateByOffset(off, cnt, func(k string, v any) bool {
					r := rank(tr, k)
					if r < off || r >= off+cnt {
						t.Errorf("IterateByOffset(%d,%d) got rank %d for %q", off, cnt, r, k)
					}
					if !has(tr, k) || obj(tr, k) != v {
						t.Errorf("IterateByOffset(%d,%d) got %q with a wrong value", off, cnt, k)
					}
					return false
				})
			}
		}
	}
}

func TestReverseIterateByOffsetRankAndValue(t *testing.T) {
	for _, tr := range trees() {
		n := size(tr)
		for off := 0; off <= n; off++ {
			for cnt := 0; cnt <= n+1; cnt++ {
				tr.ReverseIterateByOffset(off, cnt, func(k string, v any) bool {
					r := n - 1 - rank(tr, k)
					if r < off || r >= off+cnt {
						t.Errorf("ReverseIterateByOffset(%d,%d) got top rank %d for %q", off, cnt, r, k)
					}
					if !has(tr, k) || obj(tr, k) != v {
						t.Errorf("ReverseIterateByOffset(%d,%d) got %q with a wrong value", off, cnt, k)
					}
					return false
				})
			}
		}
	}
}

// p/nt/avl clamps a negative offset to 0: the walk opens at rank 0, so
// (-100, 2) visits the two smallest keys, or the two largest in reverse.
func TestNegativeOffsetClamps(t *testing.T) {
	for _, tr := range trees() {
		n := size(tr)
		var all []string
		tr.Iterate("", "", func(k string, _ any) bool { all = append(all, k); return false })
		var asc []string
		tr.IterateByOffset(-100, 2, func(k string, v any) bool {
			r := rank(tr, k)
			if r < 0 || r >= 2 {
				t.Errorf("IterateByOffset(-100,2) got rank %d for %q", r, k)
			}
			if !has(tr, k) || obj(tr, k) != v {
				t.Errorf("IterateByOffset(-100,2) got %q with a wrong value", k)
			}
			asc = append(asc, k)
			return false
		})
		limit := 2
		if n < limit {
			limit = n
		}
		if want := all[:limit]; strings.Join(asc, ",") != strings.Join(want, ",") {
			t.Errorf("IterateByOffset(-100,2) visited %q, want the smallest %q", asc, want)
		}
		var desc []string
		tr.ReverseIterateByOffset(-100, 2, func(k string, v any) bool {
			r := n - 1 - rank(tr, k)
			if r < 0 || r >= 2 {
				t.Errorf("ReverseIterateByOffset(-100,2) got top rank %d for %q", r, k)
			}
			if !has(tr, k) || obj(tr, k) != v {
				t.Errorf("ReverseIterateByOffset(-100,2) got %q with a wrong value", k)
			}
			desc = append(desc, k)
			return false
		})
		var wantR []string
		for i := n - 1; i >= 0 && len(wantR) < 2; i-- {
			wantR = append(wantR, all[i])
		}
		if strings.Join(desc, ",") != strings.Join(wantR, ",") {
			t.Errorf("ReverseIterateByOffset(-100,2) visited %q, want the largest %q", desc, wantR)
		}
	}
}

func TestTheWalksLeaveTheTree(t *testing.T) {
	for _, tr := range trees() {
		old := snap(tr)
		// assume func (t *avl.Tree) Iterate(start string, end string, cb avl.IterCbFn) bool
		//   requires acc(TreeOf_T(t), 1/2)
		//   requires cb is ObjectsIterCb(t, start, end)
		//   ensures  acc(TreeOf_T(t), 1/2)
		//   ensures  size(t) == old(size(t))
		//   ensures  forall k string :: {obj(t, k)} has(t, k) == old(has(t, k)) && obj(t, k) == old(obj(t, k))
		//   ensures  forall k string :: {obj(t, k)} has(t, k) ==> keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))
		if _ = tr.Iterate("", "", noop); !kept(tr, old) {
			t.Error("Iterate changed the tree")
		}
		// assume func (t *avl.Tree) ReverseIterate(start string, end string, cb avl.IterCbFn) bool
		//   requires acc(TreeOf_T(t), 1/2)
		//   requires cb is ObjectsReverseIterCb(t, start, end)
		//   ensures  acc(TreeOf_T(t), 1/2)
		//   ensures  size(t) == old(size(t))
		//   ensures  forall k string :: {obj(t, k)} has(t, k) == old(has(t, k)) && obj(t, k) == old(obj(t, k))
		//   ensures  forall k string :: {obj(t, k)} has(t, k) ==> keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))
		if _ = tr.ReverseIterate("", "", noop); !kept(tr, old) {
			t.Error("ReverseIterate changed the tree")
		}
	}
}

func TestTheOffsetWalksLeaveTheTree(t *testing.T) {
	for _, tr := range trees() {
		old := snap(tr)
		// assume func (t *avl.Tree) IterateByOffset(offset int, count int, cb avl.IterCbFn) bool
		//   requires acc(TreeOf_T(t), 1/2)
		//   requires cb is ObjectsIterCbOffset(t, offset, count)
		//   ensures  acc(TreeOf_T(t), 1/2)
		//   ensures  size(t) == old(size(t))
		//   ensures  forall k string :: {obj(t, k)} has(t, k) == old(has(t, k)) && obj(t, k) == old(obj(t, k))
		//   ensures  forall k string :: {obj(t, k)} has(t, k) ==> keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))
		if _ = tr.IterateByOffset(1, 2, noop); !kept(tr, old) {
			t.Error("IterateByOffset changed the tree")
		}
		// assume func (t *avl.Tree) ReverseIterateByOffset(offset int, count int, cb avl.IterCbFn) bool
		//   requires acc(TreeOf_T(t), 1/2)
		//   requires cb is ObjectsReverseIterCbOffset(t, offset, count)
		//   ensures  acc(TreeOf_T(t), 1/2)
		//   ensures  size(t) == old(size(t))
		//   ensures  forall k string :: {obj(t, k)} has(t, k) == old(has(t, k)) && obj(t, k) == old(obj(t, k))
		//   ensures  forall k string :: {obj(t, k)} has(t, k) ==> keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))
		if _ = tr.ReverseIterateByOffset(1, 2, noop); !kept(tr, old) {
			t.Error("ReverseIterateByOffset changed the tree")
		}
	}
}

func TestLedgerWalksLeaveTheTree(t *testing.T) {
	tr := avl.NewTree()
	for _, kv := range [][]any{{"a", int64(1)}, {"b", int64(0)}} {
		tr.Set(kv[0].(string), kv[1])
	}
	// assume func (t *avl.Tree) Iterate(start string, end string, cb avl.IterCbFn) bool
	//   requires acc(Tree(t), 1/2)
	//   requires cb is LedgerIterCb(t, start, end)
	//   ensures  acc(Tree(t), 1/2)
	//   ensures  keyCount(t) == old(keyCount(t))
	//   ensures  forall k string :: {bal(t, k)} bal(t, k) == old(bal(t, k))
	if _ = tr.Iterate("", "", noop); size(tr) != 2 {
		t.Error("ledger Iterate changed the tree")
	}
	// assume func (t *avl.Tree) ReverseIterate(start string, end string, cb avl.IterCbFn) bool
	//   requires acc(Tree(t), 1/2)
	//   requires cb is LedgerReverseIterCb(t, start, end)
	//   ensures  acc(Tree(t), 1/2)
	//   ensures  keyCount(t) == old(keyCount(t))
	//   ensures  forall k string :: {bal(t, k)} bal(t, k) == old(bal(t, k))
	if _ = tr.ReverseIterate("", "", noop); size(tr) != 2 {
		t.Error("ledger ReverseIterate changed the tree")
	}
	// assume func (t *avl.Tree) IterateByOffset(offset int, count int, cb avl.IterCbFn) bool
	//   requires acc(Tree(t), 1/2)
	//   requires cb is LedgerIterCbOffset(t, offset, count)
	//   ensures  acc(Tree(t), 1/2)
	//   ensures  keyCount(t) == old(keyCount(t))
	//   ensures  forall k string :: {bal(t, k)} bal(t, k) == old(bal(t, k))
	if _ = tr.IterateByOffset(0, 2, noop); size(tr) != 2 {
		t.Error("ledger IterateByOffset changed the tree")
	}
	// assume func (t *avl.Tree) ReverseIterateByOffset(offset int, count int, cb avl.IterCbFn) bool
	//   requires acc(Tree(t), 1/2)
	//   requires cb is LedgerReverseIterCbOffset(t, offset, count)
	//   ensures  acc(Tree(t), 1/2)
	//   ensures  keyCount(t) == old(keyCount(t))
	//   ensures  forall k string :: {bal(t, k)} bal(t, k) == old(bal(t, k))
	if _ = tr.ReverseIterateByOffset(0, 2, noop); size(tr) != 2 {
		t.Error("ledger ReverseIterateByOffset changed the tree")
	}
}
