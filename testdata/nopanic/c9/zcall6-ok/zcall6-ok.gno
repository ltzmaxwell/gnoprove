package main

type Z struct{ n int }

// @ nopanic
func (Z) M() int { return 1 }

type T struct{ Z }
type S struct{ T }

// @ nopanic
func F(s S) int {
	return s.M()
}

func main() { println(F(S{})) }
