package avl_pkgmap

import (
	"testing"

	"gno.land/p/nt/avl/v0"
)

var keys = []string{"", "a", "b", "zz", "é"}

// values mixes types whose underlying values coincide: address and string,
// int64 and int, so the tree's == is Go's, dynamic type included.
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

// treeStored is the value under key, nil if absent, found by walking the tree.
func treeStored(t *avl.Tree, key string) any {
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

// treeStoredAll is treeStored for every sample key.
func treeStoredAll(t *avl.Tree) []any {
	s := make([]any, len(keys))
	for i, k := range keys {
		s[i] = treeStored(t, k)
	}
	return s
}

// allEmpty: the tree holds none of the sample keys.
func allEmpty(t *avl.Tree) bool {
	for _, k := range keys {
		if treeStored(t, k) != nil {
			return false
		}
	}
	return true
}

// othersKept: treeStored(t, k) == old(treeStored(t, k)) for every sample k but key.
func othersKept(t *avl.Tree, key string, old []any) bool {
	for i, k := range keys {
		if k != key && treeStored(t, k) != old[i] {
			return false
		}
	}
	return true
}

// TestAvlPkgMapNewTree restates avl/pkgmap's NewTree clause.
func TestAvlPkgMapNewTree(t *testing.T) {
	// assume func avl.NewTree() *avl.Tree
	//   ensures  acc(Tree(result))
	//   ensures  forall k string :: {treeStored(result, k)} treeStored(result, k) == nil
	if tr := avl.NewTree(); !allEmpty(tr) {
		t.Error("a new tree holds a sample key")
	}
}

// TestAvlPkgMapClausesHoldOnTheMachine restates `speclib/avl/pkgmap.spec`.
func TestAvlPkgMapClausesHoldOnTheMachine(t *testing.T) {
	for _, key := range keys {
		for _, tr := range trees() {
			// assume func (t *avl.Tree) Get(key string) any
			//   requires acc(Tree(t), 1/4)
			//   ensures  acc(Tree(t), 1/4)
			//   ensures  same(result, treeStored(t, key))
			if got := tr.Get(key); got != treeStored(tr, key) {
				t.Errorf("Get(%q) = %v, treeStored %v", key, got, treeStored(tr, key))
			}
			// assume func (t *avl.Tree) Has(key string) bool
			//   requires acc(Tree(t), 1/4)
			//   ensures  acc(Tree(t), 1/4)
			//   ensures  result == (treeStored(t, key) != nil)
			if got := tr.Has(key); got != (treeStored(tr, key) != nil) {
				t.Errorf("Has(%q) = %v", key, got)
			}
		}
		for _, v := range values {
			for _, tr := range trees() {
				olds := treeStoredAll(tr)
				oldVal := treeStored(tr, key)
				// assume func (t *avl.Tree) Set(key string, value any) bool
				//   requires acc(Tree(t))
				//   requires value != nil
				//   ensures  acc(Tree(t))
				//   ensures  same(treeStored(t, key), old(value))
				//   ensures  forall k string :: {treeStored(t, k)} k != key ==> same(treeStored(t, k), old(treeStored(t, k)))
				//   ensures  result == (old(treeStored(t, key)) != nil)
				if r := tr.Set(key, v); treeStored(tr, key) != v || !othersKept(tr, key, olds) || r != (oldVal != nil) {
					t.Errorf("Set(%q, %v) on a tree holding %v", key, v, oldVal)
				}
			}
		}
		for _, tr := range trees() {
			olds := treeStoredAll(tr)
			oldVal := treeStored(tr, key)
			// assume func (t *avl.Tree) Remove(key string) (any, bool)
			//   requires acc(Tree(t))
			//   ensures  acc(Tree(t))
			//   ensures  treeStored(t, key) == nil
			//   ensures  forall k string :: {treeStored(t, k)} k != key ==> same(treeStored(t, k), old(treeStored(t, k)))
			//   ensures  same(result0, old(treeStored(t, key))) && result1 == (old(treeStored(t, key)) != nil)
			if r0, r1 := tr.Remove(key); treeStored(tr, key) != nil || !othersKept(tr, key, olds) || r0 != oldVal || r1 != (oldVal != nil) {
				t.Errorf("Remove(%q) on a tree holding %v", key, oldVal)
			}
		}
	}
}

func TestAvlPkgMapReadMethodsLeaveTheTree(t *testing.T) {
	for _, tr := range trees() {
		olds := treeStoredAll(tr)
		// assume func (t *avl.Tree) Size() int
		//   requires acc(Tree(t), 1/4)
		//   ensures  acc(Tree(t), 1/4)
		if _ = tr.Size(); !othersKept(tr, "\x00", olds) {
			t.Error("Size changed the tree")
		}
	}
}
