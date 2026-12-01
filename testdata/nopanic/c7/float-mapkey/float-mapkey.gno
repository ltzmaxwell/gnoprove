package main

// @ nopanic
func F(m map[float64]int, x float64) int { return m[x] }

func main() {
	m := map[float64]int{1: 2}
	println(F(m, 1))
}
