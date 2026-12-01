package main

type T struct{ X int }

var g *T

// @ nopanic
// @ ensures res0 >= 0
func G(p *T) int { return p.X }

// @ nopanic
func F() int { G(g); return g.X }

func main() { g = &T{}; println(F()) }
