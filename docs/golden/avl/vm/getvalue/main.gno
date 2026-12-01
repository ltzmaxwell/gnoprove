package main

// One lookup printed after the call. Run against avl.gno and
// broken_get_writes_value.gno: the good Get keeps the stored value.

func leaf(k string, v any) *Node {
	return &Node{key: k, value: v, height: 0, size: 1}
}

func main() {
	r := &Node{
		key: "b", value: 20, height: 1, size: 2,
		leftNode:  leaf("a", 10),
		rightNode: leaf("c", 30),
	}
	_, value, exists := r.Get("c")
	println("Get(c) exists", exists, "returns", value)
	_, again, _ := r.Get("c")
	if again != nil {
		println("the stored value is still there")
	} else {
		println("the stored value is gone")
	}
}
