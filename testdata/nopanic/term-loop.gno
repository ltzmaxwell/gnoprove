package main

// @ nopanic
func F(n int) int {
	s := 0
	for i := 0; i < n; i++ {
		s = s + i
	}
	return s
}

func main() { println(F(3)) }
