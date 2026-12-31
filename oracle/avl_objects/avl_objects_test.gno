package avl_objects

import (
	"testing"

	"gno.land/p/nt/avl/v0"
)

// item stands for T: any struct a tree holds by pointer.
type item struct{ n int }

var keys = []string{"", "a", "b", "zz", "é"}

// trees builds the sample pre-states afresh, each object its own.
func trees() []*avl.Tree {
	var out []*avl.Tree
	for _, ks := range [][]string{{}, {"a"}, {"a", "b", "zz"}, {"", "é"}} {
		t := avl.NewTree()
		for i, k := range ks {
			t.Set(k, &item{n: i})
		}
		out = append(out, t)
	}
	return out
}

// obj is the object under key, nil if absent, found by walking the tree.
func obj(t *avl.Tree, key string) *item {
	var o *item
	t.Iterate("", "", func(k string, v any) bool {
		if k == key {
			o = v.(*item)
			return true
		}
		return false
	})
	return o
}

func has(t *avl.Tree, key string) bool {
	found := false
	t.Iterate("", "", func(k string, _ any) bool {
		found = found || k == key
		return found
	})
	return found
}

// keyOf is the key a held object sits under ("" and false if none).
func keyOf(t *avl.Tree, o *item) (string, bool) {
	key, found := "", false
	t.Iterate("", "", func(k string, v any) bool {
		if v.(*item) == o {
			key, found = k, true
			return true
		}
		return false
	})
	return key, found
}

func size(t *avl.Tree) int {
	n := 0
	t.Iterate("", "", func(string, any) bool {
		n++
		return false
	})
	return n
}

// snap is what a tree holds under each sample key.
type snap struct {
	has  []bool
	obj  []*item
	size int
}

func snapshot(t *avl.Tree) snap {
	s := snap{size: size(t)}
	for _, k := range keys {
		s.has = append(s.has, has(t, k))
		s.obj = append(s.obj, obj(t, k))
	}
	return s
}

// othersKept: has and obj unchanged under every sample key but key, and
// each other held object (not v) still under its own key.
func othersKept(t *avl.Tree, key string, old snap, v *item) bool {
	for i, k := range keys {
		if k == key {
			continue
		}
		if has(t, k) != old.has[i] || obj(t, k) != old.obj[i] {
			return false
		}
		if o := obj(t, k); o != nil && o != v {
			if at, ok := keyOf(t, o); !ok || at != k {
				return false
			}
		}
	}
	return true
}

func ite(c bool, a, b int) int {
	if c {
		return a
	}
	return b
}

func TestSet(t *testing.T) {
	for _, key := range keys {
		for _, tr := range trees() {
			old, v := snapshot(tr), &item{n: 99}
			oldHas := has(tr, key)
			// assume func (t *avl.Tree) Set(key string, value any) bool
			//   requires acc(TreeOf_T(t))
			//   requires value != nil
			//   ensures  acc(TreeOf_T(t))
			//   ensures  has(t, key) && obj(t, key) == value && keyOf(t, value) == key
			//   ensures  forall k string :: {obj(t, k)} k != key ==> has(t, k) == old(has(t, k)) && obj(t, k) == old(obj(t, k))
			//   ensures  forall k string :: {obj(t, k)} k != key && has(t, k) && obj(t, k) != value ==> keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))
			//   ensures  result == old(has(t, key))
			//   ensures  size(t) == old(size(t)) + ite(old(has(t, key)), 0, 1)
			if res := tr.Set(key, v); res != oldHas || !has(tr, key) || obj(tr, key) != v ||
				!othersKept(tr, key, old, v) || size(tr) != old.size+ite(oldHas, 0, 1) {
				t.Errorf("Set(%q): result %v, has %v, size %d (was %d)", key, res, has(tr, key), size(tr), old.size)
			}
			if at, ok := keyOf(tr, v); !ok || at != key {
				t.Errorf("Set(%q): keyOf is %q", key, at)
			}
		}
	}
}

func TestGet(t *testing.T) {
	for _, key := range keys {
		for _, tr := range trees() {
			want := obj(tr, key)
			// assume func (t *avl.Tree) Get(key string) any
			//   requires acc(TreeOf_T(t), 1/4)
			//   ensures  acc(TreeOf_T(t), 1/4)
			//   ensures  result == obj(t, key)
			if got := tr.Get(key); (want == nil) != (got == nil) || (got != nil && got.(*item) != want) {
				t.Errorf("Get(%q) = %v, want %v", key, got, want)
			}
		}
	}
}

func TestRemove(t *testing.T) {
	for _, key := range keys {
		for _, tr := range trees() {
			old, oldHas, oldObj := snapshot(tr), has(tr, key), obj(tr, key)
			// assume func (t *avl.Tree) Remove(key string) (any, bool)
			//   requires acc(TreeOf_T(t))
			//   ensures  acc(TreeOf_T(t))
			//   ensures  !has(t, key)
			//   ensures  forall k string :: {obj(t, k)} k != key ==> has(t, k) == old(has(t, k)) && obj(t, k) == old(obj(t, k))
			//   ensures  forall k string :: {obj(t, k)} k != key && has(t, k) ==> keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))
			//   ensures  result1 == old(has(t, key)) && result0 == old(obj(t, key))
			//   ensures  size(t) == old(size(t)) - ite(old(has(t, key)), 1, 0)
			if v, ok := tr.Remove(key); has(tr, key) || ok != oldHas || (v == nil) != (oldObj == nil) ||
				(v != nil && v.(*item) != oldObj) || !othersKept(tr, key, old, nil) || size(tr) != old.size-ite(oldHas, 1, 0) {
				t.Errorf("Remove(%q): removed %v, has %v, size %d (was %d)", key, ok, has(tr, key), size(tr), old.size)
			}
		}
	}
}

func TestHas(t *testing.T) {
	for _, key := range keys {
		for _, tr := range trees() {
			// assume func (t *avl.Tree) Has(key string) bool
			//   requires acc(TreeOf_T(t), 1/4)
			//   ensures  acc(TreeOf_T(t), 1/4)
			//   ensures  result == has(t, key)
			if got := tr.Has(key); got != has(tr, key) {
				t.Errorf("Has(%q) = %v", key, got)
			}
		}
	}
}

// pure func size(t *avl.Tree) int
//   ensures  result >= 0
func TestSize(t *testing.T) {
	if n := size(trees()[0]); n != 0 {
		t.Errorf("an empty tree has size %d", n)
	}
	for _, tr := range trees() {
		// assume func (t *avl.Tree) Size() int
		//   requires acc(TreeOf_T(t), 1/4)
		//   ensures  acc(TreeOf_T(t), 1/4)
		//   ensures  result == size(t)
		if got := tr.Size(); got != size(tr) {
			t.Errorf("Size() = %d, want %d", got, size(tr))
		}
	}
}

// pure func obj(t *avl.Tree, key string) *T
//   ensures  !has(t, key) ==> result == nil
//   ensures  result != nil ==> isT_T(result)
// and every held object sits under one key, over every sample tree.
func TestObjIsTheHeldObject(t *testing.T) {
	if obj(trees()[0], "\x00") != nil {
		t.Error("obj on a key the tree does not hold is not nil")
	}
	for _, tr := range trees() {
		for _, k := range keys {
			o := obj(tr, k)
			if !has(tr, k) && o != nil {
				t.Errorf("obj(%q) = %v on a key the tree does not hold", k, o)
			}
			if got := tr.Get(k); got != nil {
				if _, isT := got.(*item); !isT {
					t.Errorf("Get(%q) holds a %T", k, got)
				}
			}
			if at, ok := keyOf(tr, o); o != nil && (!ok || at != k) {
				t.Errorf("keyOf(obj(%q)) = %q", k, at)
			}
		}
	}
}

// Beyond fresh objects: Set over a held key drops the old object from the
// tree (a later Remove returns the new one), re-storing a held object under
// its own key changes nothing, and Remove of an absent key is (nil, false).
// One pointer under two keys is not excluded here, by the VM: avl/objects
// excludes it at the method's exit, through the keyOf clause.
func TestSetOverAndAgain(t *testing.T) {
	for _, tr := range trees() {
		for _, key := range keys {
			if !has(tr, key) {
				if v, ok := tr.Remove(key); v != nil || ok {
					t.Errorf("Remove(%q) of an absent key = %v, %v", key, v, ok)
				}
				continue
			}
			old, n := obj(tr, key), size(tr)
			if !tr.Set(key, old) || size(tr) != n || obj(tr, key) != old {
				t.Errorf("re-storing %q changed the tree", key)
			}
			if at, ok := keyOf(tr, old); !ok || at != key {
				t.Errorf("re-stored %q: keyOf is %q", key, at)
			}
			v := &item{n: 7}
			if !tr.Set(key, v) || size(tr) != n {
				t.Errorf("Set over %q: size %d (was %d)", key, size(tr), n)
			}
			if _, held := keyOf(tr, old); held {
				t.Errorf("Set over %q: the old object is still held", key)
			}
			if got, ok := tr.Remove(key); !ok || got.(*item) != v {
				t.Errorf("Remove(%q) after Set over it = %v, %v", key, got, ok)
			}
		}
	}
}

// TestZeroAndNewTreeEmpty: a zero avl.Tree and avl.NewTree() hold no key,
// what a realm's init inhales for an objects tree it declares so (T97).
func TestZeroAndNewTreeEmpty(t *testing.T) {
	var zero avl.Tree
	for _, tr := range []*avl.Tree{&zero, avl.NewTree()} {
		if tr.Size() != 0 {
			t.Errorf("Size() = %d, want 0", tr.Size())
		}
		for _, k := range keys {
			if tr.Has(k) || obj(tr, k) != nil {
				t.Errorf("Has(%q) on an empty tree", k)
			}
		}
	}
}
