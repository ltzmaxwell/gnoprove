package main

type N struct {
	X    int
	Next *N
}

func F(p *N) int { return p.Next.X }

func main() { F(&N{}) }
