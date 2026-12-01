package main

type int struct{ n int64 }

// @ nopanic
func Make() any { return int{n: 1} }

// @ nopanic
func Use() int64 {
	x := Make()
	_ = x.(int)
	return 1
}

func main() { println(Use()) }
