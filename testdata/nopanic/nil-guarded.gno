package main

type T struct{ X int }

// @ nopanic
// @ requires p != nil && acc(p.X)
func F(p *T) int { return p.X }

func main() { println(F(&T{})) }
