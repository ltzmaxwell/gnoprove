package main

// One small tree and one lookup that misses. Run against avl.gno and
// broken_recursion.gno: the good code stops at the leaf and answers
// false, the twin calls itself on the same node and never returns.

func leaf(k string, v any) *Node {
	return &Node{key: k, value: v, height: 0, size: 1}
}

func main() {
	r := &Node{
		key: "b", value: 20, height: 1, size: 2,
		leftNode:  leaf("a", 10),
		rightNode: leaf("c", 30),
	}
	println("calling Has(z)")
	println("Has(z) =", r.Has("z"))
}
