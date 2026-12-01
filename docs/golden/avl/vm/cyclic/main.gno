package main

// A tree that ignores Has's precondition: the node is its own children.
// Run against avl.gno; Has descends forever and the VM stops it.

func main() {
	r := &Node{key: "b", height: 1, size: 2}
	r.leftNode = r
	r.rightNode = r
	println("calling Has(z) on a cyclic tree")
	println("Has(z) =", r.Has("z"))
}
