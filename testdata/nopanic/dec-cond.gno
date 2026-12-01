package main

// @ nopanic
func F(n int) int {
	i := 0
	// @ decreases n if false
	for i < n {
	}
	return i
}

func main() { println(F(5)) }
