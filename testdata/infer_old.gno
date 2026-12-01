package infer

// The explicit-permission twin of infer.gno: corpus functions copied with
// their clauses, each under the line it came from, every acc alone on its
// line in the form inference emits. infer.gno drops those lines, and
// TestInferTwins pins the two Viper outputs equal.

import (
	"chain"
	"errors"

	"gno.land/p/nt/avl/v0"
)

// @ use "std/realm"
// @ use "std/address"
// @ use "avl/ledger"

var (
	ErrUnauthorized   = errors.New("ownable: caller is not owner")
	ErrInvalidAddress = errors.New("ownable: new owner address is invalid")
)

const OwnershipTransferEvent = "OwnershipTransfer"

type Ownable struct {
	owner address
}

// from testdata/real/ownable.gno:27 (the ensures split, so acc stands alone)
// @ requires acc(o.owner, 1/2)
// @ ensures  acc(o.owner, 1/2)
// @ ensures  res0 == (addr == o.owner)
func (o *Ownable) OwnedBy(addr address) bool {
	if o == nil {
		return false
	}
	return addr == o.owner
}

// from testdata/real/ownable.gno:52
// @ requires acc(o.owner)
// @ ensures  acc(o.owner)
// @ ensures  res0 != nil ==> o.owner == old(o.owner)
// @ ensures  res0 == nil ==> o.owner == newOwner
// @ ensures  callerOf(rlm) != old(o.owner) ==> o.owner == old(o.owner)
func (o *Ownable) TransferOwnership(_ int, rlm realm, newOwner address) error {
	if !rlm.IsCurrent() {
		return ErrUnauthorized
	}
	caller := rlm.Previous().Address()
	if !o.OwnedBy(caller) {
		return ErrUnauthorized
	}
	if !newOwner.IsValid() {
		return ErrInvalidAddress
	}
	prevOwner := o.owner
	o.owner = newOwner
	chain.Emit(
		OwnershipTransferEvent,
		"from", prevOwner.String(),
		"to", newOwner.String(),
	)
	return nil
}

// An ID is a simple sequential ID generator.
type ID uint64

const maxID ID = 1<<64 - 1

// from testdata/real/seqid.gno:29
// @ requires acc(i)
// @ ensures  acc(i)
// @ ensures  old(*i) == maxID ==> !res1 && *i == old(*i)
// @ ensures  old(*i) != maxID ==> res1 && *i == old(*i) + 1 && res0 == *i
func (i *ID) TryNext() (ID, bool) {
	if *i == maxID {
		// Addition will overflow.
		return 0, false
	}
	*i++
	return *i, true
}

type Node struct {
	key       string // key is the unique identifier for the node.
	value     any    // value is the data stored in the node.
	height    int8   // height is the height of the node in the tree.
	size      int    // size is the number of leaf nodes (key-value pairs) in the subtree rooted at this node.
	leftNode  *Node  // leftNode is the left child of the node.
	rightNode *Node  // rightNode is the right child of the node.
}

// from testdata/real/avl_read.gno:42
// @ requires acc(node.height, 1/2)
// @ ensures  acc(node.height, 1/2)
// @ ensures  res0 == (node.height == 0)
// @ decreases
func (node *Node) IsLeaf() bool {
	return node.height == 0
}

type PrivateLedger struct {
	// Total supply of the token managed by this ledger.
	totalSupply int64
	// chain.Address -> int64
	balances avl.Tree
	// owner.(chain.Address)+":"+spender.(chain.Address)) -> int64
	allowances avl.Tree
}

// from testdata/real/grc20/ledger.gno:56
// @ requires acc(Tree(led.balances), 1/2)
// @ ensures  acc(Tree(led.balances), 1/2)
// @ ensures  res0 == bal(led.balances, addr)
func (led PrivateLedger) balanceOf(addr address) int64 {
	balance := led.balances.Get(addr.String())
	if balance == nil {
		return 0
	}
	return balance.(int64)
}

type Counter struct {
	n int
}

// Two full shares on pointers of one type, written by the author on an
// exported entry: Viper assumes a != b, which PREMISES names.
// @ requires owns(a.n) && owns(b.n)
// @ ensures  owns(a.n) && owns(b.n) && a.n == old(b.n) && b.n == old(a.n)
func SwapCounts(a, b *Counter) {
	a.n, b.n = b.n, a.n
}
