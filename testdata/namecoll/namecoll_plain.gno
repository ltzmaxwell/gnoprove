package main

type T struct{ n int }


func (t T) Get() int { return t.n }

var T_Get = func(t T) int { panic("boom") }


func F() int {
	return T_Get(T{})
}

func main() { println(F()) }
