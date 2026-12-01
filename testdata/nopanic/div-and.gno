package main

// @ nopanic
func F(ok bool, a, b int) int {
	if b != 0 && a/b > 1 {
		return 1
	}
	return 0
}

func main() { println(F(true, 4, 2)) }
