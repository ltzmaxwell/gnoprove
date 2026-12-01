package main

type T struct{ x int }

// @ requires p != nil ==> acc(p.x)
// @ nopanic
func F(p *T) int {
	// @ assume	p != nil
	return p.x
}

func main() { println(F(nil)) }
