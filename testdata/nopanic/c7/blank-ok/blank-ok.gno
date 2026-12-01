package main

type S struct {
	a int
	_ int
}

// @ nopanic
func F(x S) int {
	if x.a == 0 {
		return 1
	}
	return 2
}

func main() { println(F(S{1, 2})) }
