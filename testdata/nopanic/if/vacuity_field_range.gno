package main

type P struct{ x int }

// @ requires p != nil
// @ nopanic if p.x > 9223372036854775807
func F(p *P, a int) int {
	return a / p.x
}

func main() { println(F(&P{x: 1}, 1)) }
