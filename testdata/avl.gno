package avl

// Input for the P0.5 skeleton: real Gno, with the proof in comments.
//
// `// @` lines are specifications and ghost statements; they attach to the
// declaration or statement that follows. /*@ ... @*/ blocks are ghost
// declarations, currently written in Viper and passed through untranslated --
// translating the ghost language is later work.

type Node struct {
	key       string
	height    int8
	size      int
	leftNode  *Node
	rightNode *Node
}

/*@
predicate Mem(n *Node) {
  acc(n.key) && acc(n.height) && acc(n.size) &&
  acc(n.leftNode) && acc(n.rightNode) &&
  0 <= n.height && 1 <= n.size &&
  (n.height == 0 ==> n.leftNode == nil && n.rightNode == nil && n.size == 1) &&
  (n.height > 0 ==>
     n.leftNode != nil && n.rightNode != nil &&
     acc(Mem(n.leftNode)) && acc(Mem(n.rightNode)) &&
     n.size == S(n.leftNode) + S(n.rightNode))
}

pure func H(n *Node) int
  requires acc(Mem(n), wildcard)
  ensures result >= 0
  decreases
{ unfolding acc(Mem(n), wildcard) in n.height }

pure func S(n *Node) int
  requires acc(Mem(n), wildcard)
  ensures result >= 1
  decreases
{ unfolding acc(Mem(n), wildcard) in n.size }
@*/

// @ ensures res == a || res == b
// @ ensures res >= a && res >= b
func maxInt8(a, b int8) (res int8) {
	if a > b {
		return a
	}
	return b
}

// @ requires n != nil ==> acc(Mem(n), 1/2)
// @ ensures  n != nil ==> acc(Mem(n), 1/2)
// @ ensures  n == nil ==> res == 0
// @ ensures  n != nil ==> res == S(n)
func (n *Node) Size() (res int) {
	if n == nil {
		return 0
	}
	// @ unfold acc(Mem(n), 1/2)
	res = n.size
	// @ fold acc(Mem(n), 1/2)
	return res
}

// @ requires acc(n.key) && acc(n.height) && acc(n.size)
// @ requires acc(n.leftNode) && acc(n.rightNode)
// @ requires n.leftNode != nil && n.rightNode != nil
// @ requires acc(Mem(n.leftNode)) && acc(Mem(n.rightNode))
// @ ensures  acc(n.key) && acc(n.height) && acc(n.size)
// @ ensures  acc(n.leftNode) && acc(n.rightNode)
// @ ensures  n.leftNode == old(n.leftNode) && n.rightNode == old(n.rightNode)
// @ ensures  acc(Mem(n.leftNode)) && acc(Mem(n.rightNode))
// @ requires S(n.leftNode) + S(n.rightNode) <= 9223372036854775807
// @ ensures  n.size == S(n.leftNode) + S(n.rightNode)
func (n *Node) calcHeightAndSize() {
	// @ unfold acc(Mem(n.leftNode))
	// @ unfold acc(Mem(n.rightNode))
	n.height = maxInt8(n.leftNode.height, n.rightNode.height) + 1
	n.size = n.leftNode.size + n.rightNode.size
	// @ fold acc(Mem(n.leftNode))
	// @ fold acc(Mem(n.rightNode))
}
