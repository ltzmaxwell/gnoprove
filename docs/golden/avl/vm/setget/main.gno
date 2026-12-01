package main

// Tree.Set then Tree.Get. Run against avl.gno and broken_set_drop.gno:
// the good Set stores the key, the twin computes it and drops it.

func main() {
	var tr Tree
	tr.Set("b", 20)
	tr.Set("a", 10)
	tr.Set("c", 30)
	updated := tr.Set("d", 40)
	println("Set(d,40) updated", updated)
	got := tr.Get("d")
	if got != nil && got.(int) == 40 {
		println("Get(d) returns 40 / Set stored the value")
	} else {
		println("Get(d) is empty / Set dropped the value")
	}
}
