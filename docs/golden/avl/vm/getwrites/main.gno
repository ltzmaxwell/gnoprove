package main

// One small tree printed after a lookup. Run against avl.gno and
// broken_get_height.gno: a lookup must leave the stored height at 1.

func leaf(k string, v any) *Node {
	return &Node{key: k, value: v, height: 0, size: 1}
}

func main() {
	r := &Node{
		key: "b", value: 20, height: 1, size: 2,
		leftNode:  leaf("a", 10),
		rightNode: leaf("c", 30),
	}
	index, _, exists := r.Get("c")
	println("Get(c) index", index, "exists", exists)
	println("root.height after Get", r.height, "must be 1")
	if r.height == 1 {
		println("tree unchanged")
	} else {
		println("tree changed")
	}
}
