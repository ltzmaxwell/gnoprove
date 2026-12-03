package chal_n

type Node struct {
	Next *Node
	X    int
}

// @ ensures res0 == 1
func F(cb func(n *Node)) int {
	r := 1
	n := &Node{X: 1}
	cb(n)
	return r
}
