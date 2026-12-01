package main

// @ nopanic
func F(n int) int {
	if n == 0 {
		return 0
	}
	return F(n - 1)
}

func main() { println(F(3)) }
