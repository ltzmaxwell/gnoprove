package bptreesetoracle

import (
	"testing"

	"gno.land/p/nt/bptree/v0"
)

func TestBptreeSetClausesHoldOnTheMachine(t *testing.T) {
	keys := []string{"", "alice", "bob", "charlie"}
	var tr *bptree.BPTree
	// assume func bptree.NewBPTree32() *bptree.BPTree
	//   ensures result != nil && acc(BSetTree(result)) && bsetSize(result) == 0
	//   ensures forall k string :: {inBSet(result, k)} !inBSet(result, k)
	if tr = bptree.NewBPTree32(); tr == nil || tr.Size() != 0 || tr.Has("alice") {
		t.Fatal("NewBPTree32 not empty")
	}
	shadow := map[string]bool{}
	size := 0
	for _, k := range []string{"alice", "bob", "alice", ""} {
		was := shadow[k]
		// assume func (t *bptree.BPTree) Set(key string, value any) bool
		//   requires t != nil && acc(BSetTree(t))
		//   ensures  acc(BSetTree(t))
		//   ensures  inBSet(t, key) && result == old(inBSet(t, key))
		//   ensures  forall k string :: {inBSet(t, k)} k != key ==> inBSet(t, k) == old(inBSet(t, k))
		//   ensures  bsetSize(t) == old(bsetSize(t)) + ite(result, 0, 1)
		if updated := tr.Set(k, nil); updated != was {
			t.Errorf("Set(%q) = %v, want %v", k, updated, was)
		}
		if !was {
			size++
		}
		shadow[k] = true
		for _, q := range keys {
			// assume func (t *bptree.BPTree) Has(key string) bool
			//   requires t != nil && acc(BSetTree(t), 1/4)
			//   ensures  acc(BSetTree(t), 1/4)
			//   ensures  result == inBSet(t, key)
			if got := tr.Has(q); got != shadow[q] {
				t.Errorf("Has(%q) = %v, shadow %v", q, got, shadow[q])
			}
		}
		// assume func (t *bptree.BPTree) Size() int
		//   requires t != nil && acc(BSetTree(t), 1/4)
		//   ensures  acc(BSetTree(t), 1/4)
		//   ensures  result == bsetSize(t)
		if got := tr.Size(); got != size {
			t.Errorf("Size() = %d, shadow %d", got, size)
		}
	}
	preSize := tr.Size()
	// assume func (t *bptree.BPTree) IterateByOffset(offset int, count int, cb bptree.IterCbFn) bool
	//   requires t != nil && acc(BSetTree(t), 1/2)
	//   requires cb is BSetIterCbOffset(t, offset, count)
	//   ensures  acc(BSetTree(t), 1/2)
	//   ensures  bsetSize(t) == old(bsetSize(t))
	//   ensures  forall k string :: {inBSet(t, k)} inBSet(t, k) == old(inBSet(t, k))
	if tr.IterateByOffset(0, 10, func(k string, _ any) bool { return false }); tr.Size() != preSize {
		t.Errorf("IterateByOffset mutated size: %d != %d", tr.Size(), preSize)
	}
	// assume func (t *bptree.BPTree) ReverseIterateByOffset(offset int, count int, cb bptree.IterCbFn) bool
	//   requires t != nil && acc(BSetTree(t), 1/2)
	//   requires cb is BSetReverseIterCbOffset(t, offset, count)
	//   ensures  acc(BSetTree(t), 1/2)
	//   ensures  bsetSize(t) == old(bsetSize(t))
	//   ensures  forall k string :: {inBSet(t, k)} inBSet(t, k) == old(inBSet(t, k))
	if tr.ReverseIterateByOffset(0, 10, func(k string, _ any) bool { return false }); tr.Size() != preSize {
		t.Errorf("ReverseIterateByOffset mutated size: %d != %d", tr.Size(), preSize)
	}
	for _, k := range []string{"charlie", "alice", "alice", ""} {
		was := shadow[k]
		// assume func (t *bptree.BPTree) Remove(key string) (any, bool)
		//   requires t != nil && acc(BSetTree(t))
		//   ensures  acc(BSetTree(t))
		//   ensures  !inBSet(t, key) && result1 == old(inBSet(t, key))
		//   ensures  forall k string :: {inBSet(t, k)} k != key ==> inBSet(t, k) == old(inBSet(t, k))
		//   ensures  bsetSize(t) == old(bsetSize(t)) - ite(result1, 1, 0)
		if _, removed := tr.Remove(k); removed != was {
			t.Errorf("Remove(%q) = %v, want %v", k, removed, was)
		}
		if was {
			size--
		}
		delete(shadow, k)
		if tr.Size() != size || tr.Has(k) {
			t.Errorf("after Remove(%q): size=%d want %d, has=%v", k, tr.Size(), size, tr.Has(k))
		}
	}
}
