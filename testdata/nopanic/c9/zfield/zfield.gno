package main

type Z struct{ f int }
type T struct{ *Z }
type S struct{ T }

// @ nopanic
func F(s S) int {
	return s.f
}

func main() { println(F(S{})) }
