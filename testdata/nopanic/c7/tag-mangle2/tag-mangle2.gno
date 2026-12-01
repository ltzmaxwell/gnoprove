package main

type __int struct{ n int }

// @ nopanic
func Make() any { return __int{n: 1} }

// @ nopanic
func Use() int {
	x := Make()
	m := x.([]int)
	return len(m)
}

func main() { println(Use()) }
