package main

import "x/lib"

type P struct{}

func (p P) Poke() {}

func lib_Poker_Poke(p lib.Poker) { panic("boom") }

func F() int {
	var p lib.Poker = P{}
	p.Poke()
	return 1
}

func main() { println(F()) }
