package main

type T struct{ n int }

// @ nopanic
func (t T) Get() int { return t.n }

var T_Get = func(t T) int { panic("boom") }

// @ nopanic
func F() int {
	return T_Get(T{})
}

func main() { println(F()) }
