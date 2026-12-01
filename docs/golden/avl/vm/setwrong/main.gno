package main

// Set an existing inner key. Run against avl.gno and broken_set_wrong_side.gno:
// the good Set updates the value, the twin sends the key down the left side
// and the lookup then misses.

func leaf(k string, v any) *Node {
	return &Node{key: k, value: v, height: 0, size: 1}
}

func main() {
	r := &Node{
		key: "b", value: 20, height: 1, size: 2,
		leftNode:  leaf("a", 10),
		rightNode: leaf("c", 30),
	}
	n, updated := r.Set("b", 99)
	println("Set(b,99) updated", updated)
	_, value, exists := n.Get("b")
	println("Get(b) exists", exists, "returns", value)
}
