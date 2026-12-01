package main

type Z struct{}

// @ nopanic
func (Z) M() int { return 1 }

type S struct{ *Z }

// @ nopanic
func F(s S) int {
	return s.M()
}

func main() { println(F(S{})) }
