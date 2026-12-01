package main

import "gno.land/p/nt/avl/v0"

// @ requires t != nil
// @ nopanic
func F(t *avl.Tree) string {
	k, _ := t.GetByIndex(0)
	return k
}

func main() { println(F(avl.NewTree())) }
