package avl

// A callback's footprint, declared once and then bound to a parameter.
// Viper has no function values, so a call through one goes to the
// contract's method -- which is the only sound way to say what the
// callback may touch. Without a contract the call is refused.

type Node struct {
	key   string
	left  *Node
	right *Node
}

/*@
predicate Mem(n *Node) {
  acc(n.key) && acc(n.left) && acc(n.right)
}

contract Visitor(n *Node) bool
  requires acc(Mem(n), 1/2)
  ensures  acc(Mem(n), 1/2)

contract Reader(n *Node) bool
  requires acc(n.key, 1/2) && acc(n.left, 1/2) && acc(n.right, 1/2)
  ensures  acc(n.key, 1/2) && acc(n.left, 1/2) && acc(n.right, 1/2)
@*/

// @ requires cb is Visitor
// @ requires acc(Mem(node), 1/2)
// @ ensures  acc(Mem(node), 1/2)
func visit(node *Node, cb func(*Node) bool) bool {
	return cb(node)
}

// Twice: the footprint comes back from the first call, so it can be given
// to the second. That is what the contract buys.
// @ requires cb is Visitor
// @ requires acc(Mem(node), 1/2)
// @ ensures  acc(Mem(node), 1/2)
func visitTwice(node *Node, cb func(*Node) bool) bool {
	if cb(node) {
		return cb(node)
	}
	return false
}

// No contract bound: refused rather than guessed at.
func visitUnbound(node *Node, cb func(*Node) bool) bool {
	return cb(node)
}

// Passing one on: cb already meets Visitor, so it may be supplied where
// Visitor is required.
// @ requires cb is Visitor
// @ requires acc(Mem(node), 1/2)
// @ ensures  acc(Mem(node), 1/2)
func visitVia(node *Node, cb func(*Node) bool) bool {
	return visit(node, cb)
}

// @ requires cb is Reader
// @ requires acc(node.key, 1/2) && acc(node.left, 1/2) && acc(node.right, 1/2)
// @ ensures  acc(node.key, 1/2) && acc(node.left, 1/2) && acc(node.right, 1/2)
func read(node *Node, cb func(*Node) bool) bool {
	return cb(node)
}

// Supplying one: the literal carries Reader's clauses, so what Reader_call
// assumes of every callback is proved here rather than trusted.
// @ requires acc(n.key, 1/2) && acc(n.left, 1/2) && acc(n.right, 1/2)
// @ ensures  acc(n.key, 1/2) && acc(n.left, 1/2) && acc(n.right, 1/2)
func isLeafHere(n *Node) bool {
	return read(n, func(m *Node) bool {
		return m.left == nil && m.right == nil
	})
}
