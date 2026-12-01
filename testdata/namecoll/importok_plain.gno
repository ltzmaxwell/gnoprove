package main

import "x/lib"

type P struct{}

func (p P) Poke() { println("poke") }

func Poker_Poke(n int) int { return n }

func F() int {
	var p lib.Poker = P{}
	p.Poke()
	return Poker_Poke(1)
}

func main() { println(F()) }
