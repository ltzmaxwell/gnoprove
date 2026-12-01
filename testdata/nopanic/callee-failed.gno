package main

type T struct{ x int }

// @ pure
// @ nopanic
func G(p *T) int {
	return p.x
}

// @ nopanic
func F(p *T) int {
	return G(p)
}

func main() { println(F(nil)) }
