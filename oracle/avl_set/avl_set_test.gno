package avlsetoracle

import (
	"testing"

	"gno.land/p/nt/avl/v0"
)

func TestAvlSetClausesHoldOnTheMachine(t *testing.T) {
	keys := []string{"", "alice", "bob", "charlie"}
	var tr *avl.Tree
	// assume func avl.NewTree() *avl.Tree
	//   ensures result != nil && acc(SetTree(result)) && setSize(result) == 0
	//   ensures forall k string :: {inSet(result, k)} !inSet(result, k)
	if tr = avl.NewTree(); tr == nil || tr.Size() != 0 || tr.Has("alice") {
		t.Fatal("NewTree not empty")
	}
	shadow := map[string]bool{}
	size := 0
	for _, k := range []string{"alice", "bob", "alice", ""} {
		was := shadow[k]
		// assume func (t *avl.Tree) Set(key string, value any) bool
		//   requires t != nil && acc(SetTree(t))
		//   ensures  acc(SetTree(t))
		//   ensures  inSet(t, key) && result == old(inSet(t, key))
		//   ensures  forall k string :: {inSet(t, k)} k != key ==> inSet(t, k) == old(inSet(t, k))
		//   ensures  setSize(t) == old(setSize(t)) + ite(result, 0, 1)
		if updated := tr.Set(k, struct{}{}); updated != was {
			t.Errorf("Set(%q) = %v, want %v", k, updated, was)
		}
		if !was {
			size++
		}
		shadow[k] = true
		for _, q := range keys {
			// assume func (t *avl.Tree) Has(key string) bool
			//   requires t != nil && acc(SetTree(t), 1/4)
			//   ensures  acc(SetTree(t), 1/4)
			//   ensures  result == inSet(t, key)
			if got := tr.Has(q); got != shadow[q] {
				t.Errorf("Has(%q) = %v, shadow %v", q, got, shadow[q])
			}
		}
		// assume func (t *avl.Tree) Size() int
		//   requires t != nil && acc(SetTree(t), 1/4)
		//   ensures  acc(SetTree(t), 1/4)
		//   ensures  result == setSize(t)
		if got := tr.Size(); got != size {
			t.Errorf("Size() = %d, shadow %d", got, size)
		}
	}
	preSize := tr.Size()
	// assume func (t *avl.Tree) IterateByOffset(offset int, count int, cb avl.IterCbFn) bool
	//   requires t != nil && acc(SetTree(t), 1/2)
	//   requires cb is SetIterCbOffset(t, offset, count)
	//   ensures  acc(SetTree(t), 1/2)
	//   ensures  setSize(t) == old(setSize(t))
	//   ensures  forall k string :: {inSet(t, k)} inSet(t, k) == old(inSet(t, k))
	if tr.IterateByOffset(0, 10, func(k string, _ any) bool { return false }); tr.Size() != preSize {
		t.Errorf("IterateByOffset mutated size: %d != %d", tr.Size(), preSize)
	}
	// assume func (t *avl.Tree) ReverseIterateByOffset(offset int, count int, cb avl.IterCbFn) bool
	//   requires t != nil && acc(SetTree(t), 1/2)
	//   requires cb is SetReverseIterCbOffset(t, offset, count)
	//   ensures  acc(SetTree(t), 1/2)
	//   ensures  setSize(t) == old(setSize(t))
	//   ensures  forall k string :: {inSet(t, k)} inSet(t, k) == old(inSet(t, k))
	if tr.ReverseIterateByOffset(0, 10, func(k string, _ any) bool { return false }); tr.Size() != preSize {
		t.Errorf("ReverseIterateByOffset mutated size: %d != %d", tr.Size(), preSize)
	}
	for _, k := range []string{"charlie", "alice", "alice", ""} {
		was := shadow[k]
		// assume func (t *avl.Tree) Remove(key string) (any, bool)
		//   requires t != nil && acc(SetTree(t))
		//   ensures  acc(SetTree(t))
		//   ensures  !inSet(t, key) && result1 == old(inSet(t, key))
		//   ensures  forall k string :: {inSet(t, k)} k != key ==> inSet(t, k) == old(inSet(t, k))
		//   ensures  setSize(t) == old(setSize(t)) - ite(result1, 1, 0)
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
