package main

type T struct{ X int }

func F(p *T) int { return p.X }

func main() { F(nil) }
