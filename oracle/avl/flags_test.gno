package avl

import (
	"testing"

	"gno.land/p/nt/avl/v0"
)

func panics(f func()) (p bool) {
	defer func() {
		if recover() != nil {
			p = true
		}
	}()
	f()
	return
}

// TestFlagsHoldOnTheMachine restates the nopanic flags of speclib/avl/ledger.spec:
// no panic on a tree, a panic on a nil *avl.Tree, so `t != nil` is needed.
func TestFlagsHoldOnTheMachine(t *testing.T) {
	var none *avl.Tree
	for i, tr := range append(trees(), none) {
		for _, k := range keys {
			// assume func (t *avl.Tree) Get(key string) any
			//   nopanic if t != nil
			if panics(func() { tr.Get(k) }) == (tr != nil) {
				t.Errorf("Get on tree %d, key %q: flag and VM disagree", i, k)
			}
			// assume func (t *avl.Tree) Has(key string) bool
			//   nopanic if t != nil
			if panics(func() { tr.Has(k) }) == (tr != nil) {
				t.Errorf("Has on tree %d, key %q: flag and VM disagree", i, k)
			}
			// assume func (t *avl.Tree) Set(key string, value any) bool
			//   nopanic if t != nil
			if panics(func() { tr.Set(k, int64(1)) }) == (tr != nil) {
				t.Errorf("Set on tree %d, key %q: flag and VM disagree", i, k)
			}
			// assume func (t *avl.Tree) Remove(key string) (any, bool)
			//   nopanic if t != nil
			if panics(func() { tr.Remove(k) }) == (tr != nil) {
				t.Errorf("Remove on tree %d, key %q: flag and VM disagree", i, k)
			}
			// assume func (t *avl.Tree) Size() int
			//   nopanic if t != nil
			if panics(func() { tr.Size() }) == (tr != nil) {
				t.Errorf("Size on tree %d, key %q: flag and VM disagree", i, k)
			}
		}
	}
	// assume func avl.NewTree() *avl.Tree
	//   nopanic
	if panics(func() { avl.NewTree() }) {
		t.Errorf("NewTree panics")
	}
}

type valueHolder struct {
	pad  int
	tree avl.Tree
}

var valueGlobal avl.Tree

// TestValueTreeAddressNotNil backs the translator's fact (T308): the address
// of a value avl.Tree field or package variable is never nil, so no flag panics.
func TestValueTreeAddressNotNil(t *testing.T) {
	var local valueHolder
	for i, h := range []*valueHolder{{}, new(valueHolder), &local} {
		if &h.tree == nil {
			t.Errorf("holder %d: &h.tree is nil", i)
		}
		if panics(func() { h.tree.Get("k"); h.tree.Has("k"); h.tree.Set("k", int64(1)); h.tree.Remove("k"); h.tree.Size() }) {
			t.Errorf("holder %d: a flagged call on a value field panics", i)
		}
	}
	if &valueGlobal == nil || panics(func() { valueGlobal.Get("k"); valueGlobal.Has("k"); valueGlobal.Size() }) {
		t.Errorf("a flagged call on a value package variable panics")
	}
}
