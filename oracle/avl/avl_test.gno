package avl

import (
	"testing"

	"gno.land/p/nt/avl/v0"
)

var keys = []string{"", "a", "b", "zz", "é"}

var values = []int64{0, 1, 7, 1000}

// trees builds the sample pre-states afresh: empty, one key, several keys,
// and one holding a zero, which Set's contract (value >= 0) lets a client store.
func trees() []*avl.Tree {
	var out []*avl.Tree
	for _, kv := range [][]any{
		{},
		{"a", int64(5)},
		{"a", int64(1), "b", int64(2), "zz", int64(3)},
		{"a", int64(4), "b", int64(0)},
	} {
		t := avl.NewTree()
		for i := 0; i < len(kv); i += 2 {
			t.Set(kv[i].(string), kv[i+1])
		}
		out = append(out, t)
	}
	return out
}

// bal is the int64 stored at key, 0 if absent, found by walking the tree.
func bal(t *avl.Tree, key string) int64 {
	var b int64
	t.Iterate("", "", func(k string, v any) bool {
		if k == key {
			b = v.(int64)
			return true
		}
		return false
	})
	return b
}

// sum is the total of every int64 the tree holds, found by walking it.
func sum(t *avl.Tree) int64 {
	var s int64
	t.Iterate("", "", func(_ string, v any) bool {
		s += v.(int64)
		return false
	})
	return s
}

func bals(t *avl.Tree) []int64 {
	out := make([]int64, len(keys))
	for i, k := range keys {
		out[i] = bal(t, k)
	}
	return out
}

// othersKept: bal(t, k) == old(bal(t, k)) for every sample k other than key.
func othersKept(t *avl.Tree, key string, old []int64) bool {
	for i, k := range keys {
		if k != key && bal(t, k) != old[i] {
			return false
		}
	}
	return true
}


func getHolds(t *avl.Tree, key string, r any) bool {
	b := bal(t, key)
	return (r != nil || b == 0) && (r == nil || r == any(b))
}

// TestClausesHoldOnTheMachine restates `speclib/avl/ledger.spec`.
func TestClausesHoldOnTheMachine(t *testing.T) {
	for _, key := range keys {
		for _, tr := range trees() {
			// assume func (t *avl.Tree) Get(key string) any
			//   requires acc(Tree(t), 1/4)
			//   ensures  acc(Tree(t), 1/4)
			//   ensures  result == nil ==> bal(t, key) == 0
			//   ensures  result != nil ==> result == any(int64(bal(t, key)))
			if got := tr.Get(key); !getHolds(tr, key, got) {
				t.Errorf("Get(%q) = %v on a tree with bal %d", key, got, bal(tr, key))
			}
		}
		for _, v := range values {
			for _, tr := range trees() {
				old, oldBal, oldSum := bals(tr), bal(tr, key), sum(tr)
				// assume func (t *avl.Tree) Set(key string, value any) bool
				//   requires acc(Tree(t))
				//   requires value.(int64) >= 0
				//   ensures  acc(Tree(t))
				//   ensures  bal(t, key) == old(value.(int64))
				//   ensures  forall k string :: {bal(t, k)} k != key ==> bal(t, k) == old(bal(t, k))
				//   ensures  sum(t) == old(sum(t)) - old(bal(t, key)) + old(value.(int64))
				if tr.Set(key, v); bal(tr, key) != v || !othersKept(tr, key, old) || sum(tr) != oldSum-oldBal+v {
					t.Errorf("Set(%q, %d): bal %d, sum %d (was %d)", key, v, bal(tr, key), sum(tr), oldSum)
				}
			}
		}
		for _, tr := range trees() {
			old, oldBal, oldSum := bals(tr), bal(tr, key), sum(tr)
			// assume func (t *avl.Tree) Remove(key string) (any, bool)
			//   requires acc(Tree(t))
			//   ensures  acc(Tree(t))
			//   ensures  bal(t, key) == 0
			//   ensures  forall k string :: {bal(t, k)} k != key ==> bal(t, k) == old(bal(t, k))
			//   ensures  sum(t) == old(sum(t)) - old(bal(t, key))
			if tr.Remove(key); bal(tr, key) != 0 || !othersKept(tr, key, old) || sum(tr) != oldSum-oldBal {
				t.Errorf("Remove(%q): bal %d, sum %d (was %d)", key, bal(tr, key), sum(tr), oldSum)
			}
		}
	}
}


// kept: the tree still holds exactly what it held, which is all a read share
// promises; the read methods promise nothing about their result.
func kept(tr *avl.Tree, old []int64, oldSum int64) bool {
	return othersKept(tr, "\x00", old) && sum(tr) == oldSum
}

func noop(string, any) bool { return false }

func TestReadMethodsLeaveTheTree(t *testing.T) {
	for _, tr := range trees() {
		old, oldSum := bals(tr), sum(tr)
		for _, key := range keys {
			// assume func (t *avl.Tree) Has(key string) bool
			//   requires acc(Tree(t), 1/4)
			//   ensures  acc(Tree(t), 1/4)
			if _ = tr.Has(key); !kept(tr, old, oldSum) {
				t.Errorf("Has(%q) changed the tree", key)
			}
		}
		// assume func (t *avl.Tree) Size() int
		//   requires acc(Tree(t), 1/4)
		//   ensures  acc(Tree(t), 1/4)
		if _ = tr.Size(); !kept(tr, old, oldSum) {
			t.Error("Size changed the tree")
		}
		for i := 0; i < tr.Size(); i++ {
			// assume func (t *avl.Tree) GetByIndex(index int) (string, any)
			//   requires acc(Tree(t), 1/4)
			//   ensures  acc(Tree(t), 1/4)
			if _, _ = tr.GetByIndex(i); !kept(tr, old, oldSum) {
				t.Errorf("GetByIndex(%d) changed the tree", i)
			}
		}
		// assume func (t *avl.Tree) Iterate(start string, end string, cb avl.IterCbFn) bool
		//   requires acc(Tree(t), 1/4)
		//   ensures  acc(Tree(t), 1/4)
		if _ = tr.Iterate("", "", noop); !kept(tr, old, oldSum) {
			t.Error("Iterate changed the tree")
		}
		// assume func (t *avl.Tree) ReverseIterate(start string, end string, cb avl.IterCbFn) bool
		//   requires acc(Tree(t), 1/4)
		//   ensures  acc(Tree(t), 1/4)
		if _ = tr.ReverseIterate("", "", noop); !kept(tr, old, oldSum) {
			t.Error("ReverseIterate changed the tree")
		}
	}
}

// pure func bal(t *avl.Tree, key string) int
//   ensures  result >= 0
//   ensures  result <= sum(t)
// over every sample tree, and after each Set and Remove of a sample key.
func TestBalanceNeverExceedsTheSum(t *testing.T) {
	if tr := trees()[0]; bal(tr, "absent") != 0 {
		t.Errorf("bal on an absent key is %d", bal(tr, "absent"))
	}
	for _, tr := range trees() {
		if bal(tr, "absent") != 0 {
			t.Errorf("bal on an absent key is not 0")
		}
	}
	check := func(tr *avl.Tree, what string) {
		for _, k := range keys {
			if bal(tr, k) > sum(tr) {
				t.Errorf("%s: bal(%q) = %d > sum %d", what, k, bal(tr, k), sum(tr))
			}
		}
	}
	for _, tr := range trees() {
		check(tr, "sample")
		for _, key := range keys {
			for _, v := range values {
				tr.Set(key, v)
				check(tr, "after Set")
			}
			tr.Remove(key)
			check(tr, "after Remove")
		}
	}
}

// TestNewTreeEmpty: avl.NewTree() holds nothing, so every balance is 0.
func TestNewTreeEmpty(t *testing.T) {
	// assume func avl.NewTree() *avl.Tree
	//   ensures  result != nil
	//   ensures  acc(Tree(result))
	//   ensures  sum(result) == 0 && keyCount(result) == 0
	//   ensures  forall k string :: {bal(result, k)} bal(result, k) == 0
	if tr := avl.NewTree(); tr == nil {
		t.Fatal("NewTree: nil")
	}
	if tr := avl.NewTree(); sum(tr) != 0 || tr.Size() != 0 || !allZero(tr) {
		t.Errorf("NewTree: sum %d, size %d", sum(tr), tr.Size())
	}
}

// allZero: no sample key has a balance.
func allZero(tr *avl.Tree) bool {
	for _, k := range keys {
		if bal(tr, k) != 0 {
			return false
		}
	}
	return true
}

// pure func sum(t *avl.Tree) int
//   ensures  result >= 0
//   ensures  forall a string :: forall b string :: {bal(t, a), bal(t, b)} a != b ==> bal(t, a) + bal(t, b) <= result
// over random small ledgers with values near MaxInt64, every pair of distinct
// keys, and the sum held in 128 bits so it cannot wrap.
func TestLedgerPairFact(t *testing.T) {
	if sum(avl.NewTree()) != 0 {
		t.Error("sum of an empty tree is not 0")
	}
	const max = int64(9223372036854775807)
	vals := []int64{0, 1, 7, max / 2, max/2 + 1, max - 1, max}
	seed := uint64(1)
	next := func(n int) int {
		seed = seed*6364136223846793005 + 1442695040888963407
		return int((seed >> 33) % uint64(n))
	}
	for round := 0; round < 200; round++ {
		tr := avl.NewTree()
		for i := next(len(keys) + 1); i > 0; i-- {
			tr.Set(keys[next(len(keys))], vals[next(len(vals))])
		}
		hi, lo := sum128(tr)
		if hi == 0 && uint64(sum(tr)) != lo {
			t.Errorf("round %d: sum %d, the 128-bit total %d", round, sum(tr), lo)
		}
		for _, a := range keys {
			for _, b := range keys {
				// both are >= 0 and <= MaxInt64, so their sum fits a uint64
				if pair := uint64(bal(tr, a)) + uint64(bal(tr, b)); a != b && hi == 0 && pair > lo {
					t.Errorf("round %d: bal(%q) + bal(%q) = %d > sum %d", round, a, b, pair, lo)
				}
			}
		}
	}
}

// sum128 is the total of every int64 the tree holds, as a 128-bit (hi, lo).
func sum128(tr *avl.Tree) (uint64, uint64) {
	var hi, lo uint64
	tr.Iterate("", "", func(_ string, v any) bool {
		if n := uint64(v.(int64)); lo+n < lo {
			hi++
		}
		lo += uint64(v.(int64))
		return false
	})
	return hi, lo
}

// keyCount is how many keys a walk visits.
func keyCount(t *avl.Tree) int {
	n := 0
	t.Iterate("", "", func(string, any) bool {
		n++
		return false
	})
	return n
}

// keyRank is how many held keys a walk visits before key, 0 for an absent one.
func keyRank(t *avl.Tree, key string) int {
	n, at := 0, 0
	t.Iterate("", "", func(k string, _ any) bool {
		if k == key {
			at = n
		}
		n++
		return false
	})
	return at
}

// pure func keyCount(t *avl.Tree) int
//   ensures  result >= 0
// and it is what Size answers.
func TestKeyCount(t *testing.T) {
	if n := keyCount(trees()[0]); n != 0 {
		t.Errorf("an empty tree counts %d keys", n)
	}
	for _, tr := range trees() {
		if n := keyCount(tr); n < 0 || n != tr.Size() {
			t.Errorf("a walk visits %d keys, Size() = %d", n, tr.Size())
		}
	}
}

// pure func keyRank(t *avl.Tree, key string) int
//   ensures  result >= 0
// and GetByIndex finds the key at its rank.
func TestKeyRank(t *testing.T) {
	if r := keyRank(trees()[2], "zz"); r != 2 {
		t.Errorf("zz is visited at %d", r)
	}
	for _, tr := range trees() {
		for _, k := range keys {
			if !tr.Has(k) {
				continue
			}
			r := keyRank(tr, k)
			if at, _ := tr.GetByIndex(r); r < 0 || at != k {
				t.Errorf("%q has rank %d, where %q is", k, r, at)
			}
		}
	}
}
