package main

type T struct{ X int }

// @ nopanic
func F(p *T) int { return p.X }

func main() { println(F(&T{})) }
