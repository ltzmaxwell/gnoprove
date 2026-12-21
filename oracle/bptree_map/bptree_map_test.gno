package bptree_map

import (
	"testing"

	"gno.land/p/nt/bptree/v0"
)

var keys = []string{"", "a", "b", "zz", "é"}

type rec struct{ n int }

var r1, r2 = &rec{1}, &rec{2}

// values mixes pointers and basic values whose underlying values coincide.
var values = []any{r1, r2, "g1a", address("g1a"), int64(1), 1, true}

// hist is bkeyOf: the key each value was last stored under. A package
// variable cannot be written after init, so each tree carries its own.
type hist map[any]string

func set(lastKey hist, t *bptree.BPTree, k string, v any) bool {
	lastKey[v] = k
	return t.Set(k, v)
}

// trees builds the sample pre-states afresh, r1 under two keys in one.
func trees() ([]*bptree.BPTree, []hist) {
	var out []*bptree.BPTree
	var hs []hist
	for _, kv := range [][]any{
		{},
		{"a", r1},
		{"a", r1, "b", r1, "zz", r2},
		{"a", int64(1), "b", "g1a", "é", true},
	} {
		t, h := bptree.NewBPTree32(), hist{}
		for i := 0; i < len(kv); i += 2 {
			set(h, t, kv[i].(string), kv[i+1])
		}
		out, hs = append(out, t), append(hs, h)
	}
	return out, hs
}

// bstored is the value under key, nil if absent, found by walking the tree.
func bstored(t *bptree.BPTree, key string) any {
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

func snapshot(lastKey hist, t *bptree.BPTree) ([]any, []string) {
	s, ks := make([]any, len(keys)), make([]string, len(keys))
	for i, k := range keys {
		s[i] = bstored(t, k)
		ks[i] = lastKey[s[i]]
	}
	return s, ks
}

// othersKept: bstored(t, k) == old for every sample k but key, and bkeyOf of
// each value kept unless it is skip.
func othersKept(lastKey hist, t *bptree.BPTree, key string, old []any, oldKeys []string, skip any) bool {
	for i, k := range keys {
		if k == key {
			continue
		}
		if bstored(t, k) != old[i] {
			return false
		}
		if old[i] != nil && old[i] != skip && lastKey[old[i]] != oldKeys[i] {
			return false
		}
	}
	return true
}

func TestClausesHoldOnTheMachine(t *testing.T) {
	// A fresh tree is a distinct object (what acc(result.fanout) says), and
	// empty; fanout is 32 by tree.gno's NewBPTree32, and Set writes it only at 0.
	// assume func bptree.NewBPTree32() *bptree.BPTree
	//   ensures  acc(BTree(result)) && acc(result.fanout) && result.fanout == 32
	//   ensures  forall k string :: {bstored(result, k)} bstored(result, k) == nil
	if a, b := bptree.NewBPTree32(), bptree.NewBPTree32(); a == b || a.Size() != 0 || bstored(a, "a") != nil || a.Has("") {
		t.Error("NewBPTree32 is not a fresh empty tree")
	}
	for _, key := range keys {
		ts, _ := trees()
		for _, tr := range ts {
			// assume pure func (t *bptree.BPTree) Get(key string) any
			//   requires acc(BTree(t), wildcard)
			//   ensures  same(result, bstored(t, key))
			if got := tr.Get(key); got != bstored(tr, key) {
				t.Errorf("Get(%q) = %v", key, got)
			}
			// assume pure func (t *bptree.BPTree) Has(key string) bool
			//   requires acc(BTree(t), wildcard)
			//   ensures  result == (bstored(t, key) != nil)
			if got := tr.Has(key); got != (bstored(tr, key) != nil) {
				t.Errorf("Has(%q) = %v", key, got)
			}
		}
		for _, v := range values {
			ts, hs := trees()
			for i, tr := range ts {
				lastKey := hs[i]
				olds, oldk := snapshot(lastKey, tr)
				oldVal := bstored(tr, key)
				lastKey[v] = key
				// assume func (t *bptree.BPTree) Set(key string, value any) bool
				//   requires acc(BTree(t))
				//   requires value != nil
				//   ensures  acc(BTree(t))
				//   ensures  same(bstored(t, key), value) && bkeyOf(t, value) == key
				//   ensures  forall k string :: {bstored(t, k)} k != key ==> same(bstored(t, k), old(bstored(t, k)))
				//   ensures  forall v any :: {bkeyOf(t, v)} !same(v, value) ==> bkeyOf(t, v) == old(bkeyOf(t, v))
				//   ensures  result == (old(bstored(t, key)) != nil)
				if r := tr.Set(key, v); bstored(tr, key) != v || lastKey[v] != key || !othersKept(lastKey, tr, key, olds, oldk, v) || r != (oldVal != nil) {
					t.Errorf("Set(%q, %v) on a tree holding %v", key, v, oldVal)
				}
			}
		}
		ts, hs := trees()
		for i, tr := range ts {
			lastKey := hs[i]
			olds, oldk := snapshot(lastKey, tr)
			oldVal := bstored(tr, key)
			// assume func (t *bptree.BPTree) Remove(key string) (any, bool)
			//   requires acc(BTree(t))
			//   ensures  acc(BTree(t))
			//   ensures  bstored(t, key) == nil
			//   ensures  forall k string :: {bstored(t, k)} k != key ==> same(bstored(t, k), old(bstored(t, k)))
			//   ensures  forall v any :: {bkeyOf(t, v)} bkeyOf(t, v) == old(bkeyOf(t, v))
			//   ensures  same(result0, old(bstored(t, key))) && result1 == (old(bstored(t, key)) != nil)
			if r0, r1 := tr.Remove(key); bstored(tr, key) != nil || !othersKept(lastKey, tr, key, olds, oldk, nil) || r0 != oldVal || r1 != (oldVal != nil) {
				t.Errorf("Remove(%q) on a tree holding %v", key, oldVal)
			}
		}
	}
}

func TestReadMethodsLeaveTheTree(t *testing.T) {
	ts, hs := trees()
	for i, tr := range ts {
		lastKey := hs[i]
		olds, oldk := snapshot(lastKey, tr)
		// assume pure func (t *bptree.BPTree) Size() int
		//   requires acc(BTree(t), wildcard)
		if _ = tr.Size(); !othersKept(lastKey, tr, "\x00", olds, oldk, nil) {
			t.Error("Size changed the tree")
		}
	}
}
