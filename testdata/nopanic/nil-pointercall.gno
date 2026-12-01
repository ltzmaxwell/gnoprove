package main

type T struct{ X int }

// @ nopanic
func (p *T) Get() int { return 0 }

// @ nopanic
func F(p *T) int { return p.Get() }

func main() { println(F(nil)) }
