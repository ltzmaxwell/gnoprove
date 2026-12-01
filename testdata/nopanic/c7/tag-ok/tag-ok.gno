package main

type Foo struct{ n int }

// @ nopanic
func Use() int {
	var x any = Foo{n: 1}
	y := x.(Foo)
	return y.n
}

func main() { println(Use()) }
