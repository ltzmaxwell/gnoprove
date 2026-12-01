package main

type T struct{ n int }

func (t T) Get() int { return t.n }

// @ nopanic
func F(p *T) int {
	f := p.Get
	_ = f
	return 1
}

func main() { println(F(nil)) }
