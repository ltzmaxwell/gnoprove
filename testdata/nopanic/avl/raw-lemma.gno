package main

type Node struct {
	key       string
	value     any
	height    int8
	size      int
	leftNode  *Node
	rightNode *Node
}

type Tree struct{ node *Node }

// @ use "avl/node"

// @ requires node != nil && acc(Mem(node))
// @ ensures node != nil && acc(MemS(node))
// @ nopanic
func F(node *Node) {
	// @ raw unfold acc(Mem(node))
	// @ raw fold acc(Mem(node))
	// @ raw memToSkew(node)
	_ = node
}
