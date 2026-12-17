package avl_map

import (
	"testing"

	"gno.land/p/nt/avl/v0"
)

var keys = []string{"", "a", "b", "zz", "é"}

// values mixes types whose underlying values coincide: address and string,
// int64 and int, so countOf's == is Go's, dynamic type included.
var values = []any{address("g1a"), address("g1b"), "g1a", int64(1), 1, true, false}

// trees builds the sample pre-states afresh: empty, one key, several keys
// sharing a value, and mixed types.
func trees() []*avl.Tree {
	var out []*avl.Tree
	for _, kv := range [][]any{
		{},
		{"a", address("g1a")},
		{"a", address("g1a"), "b", address("g1a"), "zz", address("g1b")},
		{"a", int64(1), "b", "g1a", "é", true},
	} {
		t := avl.NewTree()
		for i := 0; i < len(kv); i += 2 {
			t.Set(kv[i].(string), kv[i+1])
		}
		out = append(out, t)
	}
	return out
}

// stored is the value under key, nil if absent, found by walking the tree.
func stored(t *avl.Tree, key string) any {
	var out any
	t.Iterate("", "", func(k string, v any) bool {
		if k == key {
			out = v
			return true
		}
		return false
	})
	return out
}

// countOf is how many keys hold a value == v, found by walking the tree.
func countOf(t *avl.Tree, v any) int {
	n := 0
	t.Iterate("", "", func(_ string, x any) bool {
		if v != nil && x == v {
			n++
		}
		return false
	})
	return n
}

func snapshot(t *avl.Tree) ([]any, []int) {
	s := make([]any, len(keys))
	for i, k := range keys {
		s[i] = stored(t, k)
	}
	c := make([]int, len(values))
	for i, v := range values {
		c[i] = countOf(t, v)
	}
	return s, c
}

// othersKept: stored(t, k) == old(stored(t, k)) for every sample k but key.
func othersKept(t *avl.Tree, key string, old []any) bool {
	for i, k := range keys {
		if k != key && stored(t, k) != old[i] {
			return false
		}
	}
	return true
}

func ite(c bool) int {
	if c {
		return 1
	}
	return 0
}

// counted: for every sample v, countOf(t, v) == old - (old stored == v) + (value == v);
// value nil is Remove.
func counted(t *avl.Tree, oldVal, value any, old []int) bool {
	for i, v := range values {
		if countOf(t, v) != old[i]-ite(oldVal == v)+ite(value != nil && value == v) {
			return false
		}
	}
	return true
}

// TestClausesHoldOnTheMachine restates `speclib/avl/map.spec`.
func TestClausesHoldOnTheMachine(t *testing.T) {
	for _, key := range keys {
		for _, tr := range trees() {
			// assume func (t *avl.Tree) Get(key string) any
			//   requires acc(MapTree(t), 1/4)
			//   ensures  acc(MapTree(t), 1/4)
			//   ensures  same(result, stored(t, key))
			if got := tr.Get(key); got != stored(tr, key) {
				t.Errorf("Get(%q) = %v, stored %v", key, got, stored(tr, key))
			}
			// assume func (t *avl.Tree) Has(key string) bool
			//   requires acc(MapTree(t), 1/4)
			//   ensures  acc(MapTree(t), 1/4)
			//   ensures  result == (stored(t, key) != nil)
			if got := tr.Has(key); got != (stored(tr, key) != nil) {
				t.Errorf("Has(%q) = %v", key, got)
			}
		}
		for _, v := range values {
			for _, tr := range trees() {
				olds, oldc := snapshot(tr)
				oldVal := stored(tr, key)
				// assume func (t *avl.Tree) Set(key string, value any) bool
				//   requires acc(MapTree(t))
				//   requires value != nil
				//   ensures  acc(MapTree(t))
				//   ensures  same(stored(t, key), old(value))
				//   ensures  forall k string :: {stored(t, k)} k != key ==> same(stored(t, k), old(stored(t, k)))
				//   ensures  forall v any :: {countOf(t, v)} v != nil ==> countOf(t, v) == old(countOf(t, v)) - ite(same(old(stored(t, key)), v), 1, 0) + ite(same(old(value), v), 1, 0)
				//   ensures  result == (old(stored(t, key)) != nil)
				if r := tr.Set(key, v); stored(tr, key) != v || !othersKept(tr, key, olds) || !counted(tr, oldVal, v, oldc) || r != (oldVal != nil) {
					t.Errorf("Set(%q, %v) on a tree holding %v", key, v, oldVal)
				}
			}
		}
		for _, tr := range trees() {
			olds, oldc := snapshot(tr)
			oldVal := stored(tr, key)
			// assume func (t *avl.Tree) Remove(key string) (any, bool)
			//   requires acc(MapTree(t))
			//   ensures  acc(MapTree(t))
			//   ensures  stored(t, key) == nil
			//   ensures  forall k string :: {stored(t, k)} k != key ==> same(stored(t, k), old(stored(t, k)))
			//   ensures  forall v any :: {countOf(t, v)} v != nil ==> countOf(t, v) == old(countOf(t, v)) - ite(same(old(stored(t, key)), v), 1, 0)
			//   ensures  same(result0, old(stored(t, key))) && result1 == (old(stored(t, key)) != nil)
			if r0, r1 := tr.Remove(key); stored(tr, key) != nil || !othersKept(tr, key, olds) || !counted(tr, oldVal, nil, oldc) || r0 != oldVal || r1 != (oldVal != nil) {
				t.Errorf("Remove(%q) on a tree holding %v", key, oldVal)
			}
		}
	}
}

func TestReadMethodsLeaveTheTree(t *testing.T) {
	for _, tr := range trees() {
		olds, oldc := snapshot(tr)
		// assume func (t *avl.Tree) Size() int
		//   requires acc(MapTree(t), 1/4)
		//   ensures  acc(MapTree(t), 1/4)
		if _ = tr.Size(); !othersKept(tr, "\x00", olds) || !counted(tr, nil, nil, oldc) {
			t.Error("Size changed the tree")
		}
	}
}

// pure func countOf(t *avl.Tree, v any) int
//   ensures  result >= 0
// holds by construction of the walk; a nil v counts nothing, as the module says.
func TestCountOfNil(t *testing.T) {
	if countOf(trees()[0], nil) != 0 {
		t.Error("countOf(nil) != 0")
	}
	for _, tr := range trees() {
		if countOf(tr, nil) != 0 {
			t.Error("countOf(nil) != 0")
		}
	}
}
