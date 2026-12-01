package main

// @ nopanic
func F(x float64) int {
	if x != x {
		panic("nan")
	}
	return 1
}

func main() { println(F(1.5)) }
