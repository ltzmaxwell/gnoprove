package main

func F(n int) int {
	s := make([]int, 0, 1)
	s = append(s, n)
	d := make([]int, 3)
	return copy(d, s)
}

func main() { println(F(7)) }
