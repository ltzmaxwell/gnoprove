package main

type Z struct{}

// @ nopanic
func (Z) M() int { return 1 }

// @ nopanic
func (*Z) PM() int { return 1 }

type S struct{ *Z }
type E struct{ f int }
type SE struct{ *E }
// @ nopanic
func G() int { return 0 }; func F(s S) int { return s.M() }
func main() { println(F(S{})) }
