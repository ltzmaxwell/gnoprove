package main

func F(n int) int {
	if n == 0 {
		panic("explicit panic in F")
	}
	return n
}

func main() { F(0) }
