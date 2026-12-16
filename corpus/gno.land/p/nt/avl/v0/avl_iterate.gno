package avl

// Verbatim from gno.land/p/nt/avl/v0 (tree.gno, node.gno). The path that
// needed closures: Tree.Iterate hands TraverseInRange a function literal
// that captures the caller's callback and calls it. The traversal itself is
// assumed -- its contract is a premise, and the report says so -- because
// proving an AVL walk is a separate piece of work from carrying a closure
// through one.

type Node struct {
	key       string // key is the unique identifier for the node.
	value     any    // value is the data stored in the node.
	height    int8   // height is the height of the node in the tree.
	size      int    // size is the number of leaf nodes (key-value pairs) in the subtree rooted at this node.
	leftNode  *Node  // leftNode is the left child of the node.
	rightNode *Node  // rightNode is the right child of the node.
}

type IterCbFn func(key string, value any) bool

// The zero struct can be used as an empty tree.
type Tree struct {
	node *Node
}

/*@
// What a traversal callback may touch: the node it is handed, readable and
// handed back, so a visitor cannot restructure the tree under the walk.
// Stated field by field rather than behind a predicate, because the body
// that uses it is upstream code and cannot carry an unfold.
contract NodeVisitor(n *Node) bool
  requires acc(n.key, 1/2) && acc(n.value, 1/2)
  ensures  acc(n.key, 1/2) && acc(n.value, 1/2)

// An iteration callback is handed a key and a value and touches no tree
// memory of its own.
contract IterCb(key string, value any) bool

// The walk itself is abstracted: proving an AVL traversal is a separate
// piece of work from carrying a closure through one, and the report names
// this as a premise so the distinction is not lost.
assume func (node *Node) TraverseInRange(start string, end string, ascending bool, leavesOnly bool, cb func(*Node) bool) bool
  requires cb is NodeVisitor
  requires acc(node.key, 1/2) && acc(node.value, 1/2)
  ensures  acc(node.key, 1/2) && acc(node.value, 1/2)
@*/

// Key returns the key of the node.
// @ requires reads(node.key)
// @ ensures  reads(node.key) && result == node.key
func (node *Node) Key() string {
	return node.key
}

// Value returns the value of the node.
// @ requires reads(node.value)
// @ ensures  reads(node.value) && same(result, node.value)
func (node *Node) Value() any {
	return node.value
}

// Iterate performs an in-order traversal of the tree within the specified key range.
// It calls the provided callback function for each key-value pair encountered.
// If the callback returns true, the iteration is stopped.
// @ requires cb is IterCb
// @ requires owns(tree.node) && reads(tree.node.key) && reads(tree.node.value)
// @ ensures  owns(tree.node) && reads(tree.node.key) && reads(tree.node.value)
func (tree *Tree) Iterate(start, end string, cb IterCbFn) bool {
	return tree.node.TraverseInRange(start, end, true, true,
		func(node *Node) bool {
			return cb(node.Key(), node.Value())
		},
	)
}
