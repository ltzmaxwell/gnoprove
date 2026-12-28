package slotfield

// A function-typed field or package-level variable marked `// @ slot C` is
// a contracted slot: every store into it owes a fit against C, a call
// through it goes to C_call, and whoever holds the slot holds its env.

type Node struct {
	left  *Node
	right *Node
}

type walker struct {
	n int
	// @ slot Visitor
	cb func(*Node) bool
}

/*@
contract Visitor(n *Node) bool
  requires acc(n.left, 1/2) && acc(n.right, 1/2)
  ensures  acc(n.left, 1/2) && acc(n.right, 1/2)

contract Hook(a int) int
  requires a >= 0 && a < 1000
  ensures  result >= a

predicate Walk(w *walker) {
  acc(w.n) && acc(w.cb)
}
@*/

// @ slot Hook
var hook func(int) int

// @ requires acc(n.left, 1/2) && acc(n.right, 1/2)
// @ ensures  acc(n.left, 1/2) && acc(n.right, 1/2)
func isLeaf(n *Node) bool {
	return n.left == nil && n.right == nil
}

// Filled from a named function: fit_Visitor_isLeaf.
// @ requires acc(w.n) && acc(w.cb)
// @ ensures  acc(w.n) && acc(w.cb) && w.cb != nil
func setLeaf(w *walker) {
	w.cb = isLeaf
}

// Filled from a literal, in a composite literal: the literal is checked
// against Visitor as it is lifted.
// @ ensures acc(Walk(res0))
func newWalker() *walker {
	w := &walker{n: 0, cb: func(m *Node) bool {
		return m.left == nil
	}}
	// @ fold Walk(w)
	return w
}

// Called through the field: Visitor_call on w.cb, which must not be nil.
// @ requires acc(w.n) && acc(w.cb) && w.cb != nil
// @ requires acc(node.left, 1/2) && acc(node.right, 1/2)
// @ ensures  acc(w.n) && acc(w.cb)
// @ ensures  acc(node.left, 1/2) && acc(node.right, 1/2)
func (w *walker) visit(node *Node) bool {
	return w.cb(node)
}

// Through the predicate, which carries the slot's env.
// @ requires acc(Walk(w))
// @ requires acc(node.left, 1/2) && acc(node.right, 1/2)
// @ ensures  acc(Walk(w))
// @ ensures  acc(node.left, 1/2) && acc(node.right, 1/2)
func walkOnce(w *walker, node *Node) bool {
	// @ unfold Walk(w)
	ok := false
	if w.cb != nil {
		ok = w.cb(node)
	}
	// @ fold Walk(w)
	return ok
}

// An exported entry, called back into from the hook below.
// @ requires a >= 0 && a < 1000
// @ ensures  res0 == a + 1
func Next(a int) int {
	return a + 1
}

// A hook that calls back into the package through an exported entry.
// @ requires a >= 0 && a < 1000
// @ ensures  res0 >= a
func bounce(a int) int {
	return Next(a)
}

// Filled from a named function: fit_Hook_bounce.
func Install() {
	hook = bounce
}

// Called through the package-level slot: it may re-enter, so what an
// exported function reaches is forgotten after it (RE-ENTERED).
// @ requires a >= 0 && a < 1000
// @ ensures  res0 >= 0
func Run(a int) int {
	if hook == nil {
		return a
	}
	return hook(a)
}

// A same-contract slot-to-slot copy moves the env: s holds it now, and t
// keeps its field, naming the same closure, whose env it no longer holds.
// @ requires acc(s.cb) && acc(t.cb)
// @raw ensures acc(s.walker_cb) && acc(t.walker_cb) && s.walker_cb == old(t.walker_cb) && t.walker_cb == s.walker_cb
// @raw ensures s.walker_cb != null ==> ClosureEnv(s.walker_cb)
func slotMove(s, t *walker) {
	s.cb = t.cb
}
