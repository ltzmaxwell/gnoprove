package main

type T struct{ n int }

func (t T) Get() int { return t.n }

type Fn func(t T) int

var T_Get Fn

func F() int { return T_Get(T{}) }

func main() { println(F()) }
