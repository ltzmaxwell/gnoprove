package main

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

// @ requires acc(Tree(t), 1/2)
// @ requires bal(t, k) <= sum(t)
// @ ensures acc(Tree(t), 1/2)
// @ ensures result == x
// @ nopanic
func F(t *avl.Tree, k string, x int) int { return x }

func main() { println(F(avl.NewTree(), "k", 1)) }
