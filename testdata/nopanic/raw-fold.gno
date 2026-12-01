package main

/*@
predicate P(x int) { x == x }
@*/

// @ nopanic
func F() int {
	// @ raw fold acc(P(1))
	// @ raw unfold acc(P(1))
	return 1
}

func main() { println(F()) }
