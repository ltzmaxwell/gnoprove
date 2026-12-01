package main

// @ nopanic
func F() int {
	i := 0
L:
	i++
	goto L
	return i
}

func main() { println(F()) }
