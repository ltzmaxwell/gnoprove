package main

// One lookup that must find a leaf. Run against avl.gno and
// broken_get_wrong_answer.gno: Get(a) must return the stored value.

func leaf(k string, v any) *Node {
	return &Node{key: k, value: v, height: 0, size: 1}
}

func main() {
	r := &Node{
		key: "b", value: 20, height: 1, size: 2,
		leftNode:  leaf("a", 10),
		rightNode: leaf("c", 30),
	}
	index, value, exists := r.Get("a")
	println("Get(a) index", index, "exists", exists)
	if exists && value == 10 {
		println("returns the stored value")
	} else {
		println("returns a wrong answer")
	}
}
