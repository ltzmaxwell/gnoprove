package avl

// A package function passed where a contract is required. Its value is a
// closure with an empty environment, and the translator owes one fit per
// (function, contract) pair: fit_C_g, which proves g meets C.

type Node struct {
	key   string
	left  *Node
	right *Node
}

/*@
contract Visitor(n *Node) bool
  requires acc(n.left, 1/2) && acc(n.right, 1/2)
  ensures  acc(n.left, 1/2) && acc(n.right, 1/2)

contract Bracket(s string) string
  requires true
  ensures  len(result) == len(s) + 2

contract Above(a int) int
  requires a >= 0 && a < 100
  ensures  result > a
@*/

// @ requires cb is Visitor
// @ requires acc(node.left, 1/2) && acc(node.right, 1/2)
// @ ensures  acc(node.left, 1/2) && acc(node.right, 1/2)
func visit(node *Node, cb func(*Node) bool) bool {
	return cb(node)
}

// @ requires acc(n.left, 1/2) && acc(n.right, 1/2)
// @ ensures  acc(n.left, 1/2) && acc(n.right, 1/2)
func isLeaf(n *Node) bool {
	return n.left == nil && n.right == nil
}

// @ requires acc(node.left, 1/2) && acc(node.right, 1/2)
// @ ensures  acc(node.left, 1/2) && acc(node.right, 1/2)
func visitLeaf(node *Node) bool {
	return visit(node, isLeaf)
}

// Through a local: h stands for isLeaf, and the slot it reaches is fitted.
// @ requires acc(node.left, 1/2) && acc(node.right, 1/2)
// @ ensures  acc(node.left, 1/2) && acc(node.right, 1/2)
func viaAlias(node *Node) bool {
	h := isLeaf
	return visit(node, h)
}

// @ requires cb is Bracket
// @ ensures  len(res0) == len(s) + 2
func bracket(s string, cb func(string) string) string {
	return cb(s)
}

// No contract: its fit inlines the body, since a call would prove nothing.
func fitPlain(s string) string {
	return "<" + s + ">"
}

// @ ensures len(res0) == len(s) + 2
func useFitPlain(s string) string {
	return bracket(s, fitPlain)
}

// @ requires cb is Above
// @ requires a >= 0 && a < 100
// @ ensures  res0 > a
func above(cb func(int) int, a int) int {
	return cb(a)
}

// Its own contract is weaker in what it needs and stronger in what it
// gives than Above, so the fit proves it from the contract alone.
// @ requires a >= -5 && a < 1000
// @ ensures  res0 == a + 1
func plusOne(a int) int {
	return a + 1
}

// @ ensures res0 > 7
func usePlusOne() int {
	return above(plusOne, 7)
}

// No contract, and a local named like Above's parameter: the inlined body
// renames it apart rather than falling back to a call that proves nothing.
func gcoll(b int) int {
	a := 0
	return b + 1 + a
}

// @ ensures res0 > 7
func useGcoll() int {
	return above(gcoll, 7)
}

// It panics for part of Above's domain: the fit is discharged on that path,
// so CALLBACKS says the panic path proves nothing rather than totality.
func fitPanics(a int) int {
	if a > 50 {
		panic("too big")
	}
	return a + 1
}

// @ requires a >= 0 && a < 100
// @ ensures  res0 > a
func useFitPanics(a int) int { return above(fitPanics, a) }
