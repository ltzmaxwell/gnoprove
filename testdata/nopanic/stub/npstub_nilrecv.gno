package main

import "gno.land/p/nt/avl/v0"

// @ nopanic
func F() any {
	var t *avl.Tree
	return t.Get("k")
}

func main() { println(F()) }
